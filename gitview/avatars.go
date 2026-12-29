package gitview

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	_ "golang.org/x/image/webp"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Commit authors' avatars come from the GitHub account their email belongs
// to, including GitHub's noreply addresses, else from Gravatar. Each is read
// once per session and kept on disk by the hash of the email, so the history
// draws without a request per row: a picture for avatarMaxAge, and the
// answer that an email has none for avatarMissingMaxAge. A stale picture
// stays in use when neither service can be reached.
const (
	avatarMaxAge        = 7 * 24 * time.Hour
	avatarMissingMaxAge = 24 * time.Hour
	// avatarPixels is the size requested, sharp at three times a row's
	// avatar.
	avatarPixels = 64
	// avatarMaxBytes bounds a downloaded picture.
	avatarMaxBytes = 1 << 20
	// avatarFetches bounds the reads running at once.
	avatarFetches = 4
	// avatarCacheMaxEntries bounds how many email hashes stay in memory.
	avatarCacheMaxEntries = 256
	// avatarCacheMaxBytes bounds the total image bytes kept in memory.
	avatarCacheMaxBytes = 16 << 20
	// avatarEmailHashMaxEntries bounds cached email-to-SHA256 entries.
	avatarEmailHashMaxEntries = 512
)

// githubUnknownEmail asks GitHub for its default picture, which it answers
// for every email without an account.
const githubUnknownEmail = "nobody@gitview.invalid"

type avatarEntry struct {
	key  string
	data []byte
	uri  string
}

func makeAvatarURI(key string, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	var hexBuf [16]byte
	hex.Encode(hexBuf[:], sum[:8])
	return "avatar:" + key + ":" + string(hexBuf[:])
}

// avatarCache holds the authors' avatars by email hash: a picture, or nil
// while reading or when the author has none. Entries stay bounded by
// maxEntries and maxBytes using LRU eviction.
type avatarCache struct {
	// dir keeps the downloaded pictures; github and gravatar are the
	// services' avatar URLs.
	dir, github, gravatar string
	client                *http.Client
	ctx                   context.Context
	cancel                context.CancelFunc

	// cacheMu protects images, order, totalBytes, retry and inFlight.
	cacheMu    sync.Mutex
	maxEntries int
	maxBytes   int
	totalBytes int
	order      *list.List
	images     map[string]*list.Element
	// retry records keys whose fetch failed transiently so Reload can try
	// again without retrying on every view invalidation.
	retry       map[string]bool
	inFlight    map[string]struct{}
	emailHashes map[string]string
	slots       chan struct{}

	// githubDefault is GitHub's picture for an email without an account,
	// read once it is first needed.
	mu            sync.Mutex
	githubDefault []byte
}

func newAvatarCache(dir string) *avatarCache {
	ctx, cancel := context.WithCancel(context.Background())
	return &avatarCache{
		dir: dir, github: "https://avatars.githubusercontent.com/u/e", gravatar: "https://gravatar.com/avatar/",
		client: &http.Client{Timeout: 15 * time.Second}, ctx: ctx, cancel: cancel,
		maxEntries: avatarCacheMaxEntries, maxBytes: avatarCacheMaxBytes,
		order: list.New(), images: map[string]*list.Element{},
		retry: map[string]bool{}, inFlight: map[string]struct{}{},
		emailHashes: map[string]string{},
		slots:       make(chan struct{}, avatarFetches),
	}
}

func (ac *avatarCache) close() {
	if ac.cancel != nil {
		ac.cancel()
	}
}

func (ac *avatarCache) clearRetry() {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	for key := range ac.retry {
		ac.deleteLocked(key)
	}
}

func (ac *avatarCache) needsRetry(key string) bool {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	return ac.retry[key]
}

// lookupOrStart returns the cached picture for key (promoting it as most
// recently used) or reports whether the caller should start fetching key.
func (ac *avatarCache) lookupOrStart(key string) ([]byte, bool) {
	data, _, start := ac.lookupOrStartWithURI(key)
	return data, start
}

// lookupOrStartWithURI returns the cached picture and its synthetic URI for key
// (promoting it as most recently used) or reports whether the caller should
// start fetching key.
func (ac *avatarCache) lookupOrStartWithURI(key string) ([]byte, string, bool) {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	if elem, ok := ac.images[key]; ok {
		ac.order.MoveToFront(elem)
		entry := elem.Value.(*avatarEntry)
		return entry.data, entry.uri, false
	}
	if _, busy := ac.inFlight[key]; busy {
		return nil, "", false
	}
	ac.inFlight[key] = struct{}{}
	ac.putLocked(key, nil)
	delete(ac.retry, key)
	return nil, "", true
}

func (ac *avatarCache) finishFetch(key string) {
	ac.cacheMu.Lock()
	delete(ac.inFlight, key)
	ac.cacheMu.Unlock()
}

func (ac *avatarCache) get(key string) ([]byte, bool) {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	elem, ok := ac.images[key]
	if !ok {
		return nil, false
	}
	ac.order.MoveToFront(elem)
	return elem.Value.(*avatarEntry).data, true
}

func (ac *avatarCache) put(key string, data []byte) bool {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	stored := ac.putLocked(key, data)
	delete(ac.retry, key)
	return stored
}

func (ac *avatarCache) completeImage(key string, data []byte) bool {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	delete(ac.inFlight, key)
	stored := ac.putLocked(key, data)
	delete(ac.retry, key)
	return stored
}

func (ac *avatarCache) completeMissing(key string) {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	delete(ac.inFlight, key)
	if elem, ok := ac.images[key]; ok {
		if len(elem.Value.(*avatarEntry).data) > 0 {
			return
		}
		delete(ac.retry, key)
		return
	}
	ac.putLocked(key, nil)
	delete(ac.retry, key)
}

func (ac *avatarCache) completeTransient(key string) {
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	delete(ac.inFlight, key)
	if elem, ok := ac.images[key]; ok {
		if len(elem.Value.(*avatarEntry).data) > 0 {
			return
		}
		ac.order.MoveToFront(elem)
		ac.retry[key] = true
		return
	}
	ac.putLocked(key, nil)
	if _, ok := ac.images[key]; ok {
		ac.retry[key] = true
	}
}

func (ac *avatarCache) putLocked(key string, data []byte) bool {
	if ac.maxBytes > 0 && len(data) > ac.maxBytes {
		ac.deleteLocked(key)
		return false
	}
	if elem, ok := ac.images[key]; ok {
		entry := elem.Value.(*avatarEntry)
		ac.totalBytes += len(data) - len(entry.data)
		entry.data = data
		entry.uri = makeAvatarURI(key, data)
		ac.order.MoveToFront(elem)
		ac.evictLocked()
		return true
	}
	elem := ac.order.PushFront(&avatarEntry{key: key, data: data, uri: makeAvatarURI(key, data)})
	ac.images[key] = elem
	ac.totalBytes += len(data)
	ac.evictLocked()
	return true
}

func (ac *avatarCache) deleteLocked(key string) {
	if elem, ok := ac.images[key]; ok {
		entry := elem.Value.(*avatarEntry)
		ac.totalBytes -= len(entry.data)
		ac.order.Remove(elem)
		delete(ac.images, key)
	}
	delete(ac.retry, key)
}

func (ac *avatarCache) evictLocked() {
	for (ac.maxEntries > 0 && len(ac.images) > ac.maxEntries) || (ac.maxBytes > 0 && ac.totalBytes > ac.maxBytes) {
		back := ac.order.Back()
		if back == nil {
			break
		}
		ac.deleteLocked(back.Value.(*avatarEntry).key)
	}
}

// avatarHash is Gravatar's key for an email: the SHA-256 of its trimmed,
// lowercase form.
func avatarHash(email string) string {
	trimmed := strings.TrimSpace(email)
	var sum [sha256.Size]byte
	if len(trimmed) <= 128 {
		var buf [128]byte
		ascii := true
		for i := 0; i < len(trimmed); i++ {
			c := trimmed[i]
			if c >= 0x80 {
				ascii = false
				break
			}
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			buf[i] = c
		}
		if ascii {
			sum = sha256.Sum256(buf[:len(trimmed)])
			var hexBuf [sha256.Size * 2]byte
			hex.Encode(hexBuf[:], sum[:])
			return string(hexBuf[:])
		}
	}
	sum = sha256.Sum256([]byte(strings.ToLower(trimmed)))
	var hexBuf [sha256.Size * 2]byte
	hex.Encode(hexBuf[:], sum[:])
	return string(hexBuf[:])
}

// emailHash returns the cached Gravatar SHA-256 hash for email, computing and
// memoizing it once per unique email up to avatarEmailHashMaxEntries.
func (ac *avatarCache) emailHash(email string) string {
	ac.cacheMu.Lock()
	if h, ok := ac.emailHashes[email]; ok {
		ac.cacheMu.Unlock()
		return h
	}
	ac.cacheMu.Unlock()

	h := avatarHash(email)

	ac.cacheMu.Lock()
	if ac.emailHashes == nil {
		ac.emailHashes = make(map[string]string, 32)
	} else if len(ac.emailHashes) >= avatarEmailHashMaxEntries {
		clear(ac.emailHashes)
	}
	ac.emailHashes[email] = h
	ac.cacheMu.Unlock()
	return h
}

// avatar returns the picture of email, or nil while it is read or when
// there is none. The first request starts reading it in the background;
// the result is applied on the engine, showing the view again.
func (v *View) avatar(email string) []byte {
	if v.avatars == nil || strings.TrimSpace(email) == "" {
		return nil
	}
	data, _ := v.avatarWithURIByKey(email, v.avatars.emailHash(email))
	return data
}

func (v *View) avatarByKey(email, key string) []byte {
	data, _ := v.avatarWithURIByKey(email, key)
	return data
}

func (v *View) avatarWithURIByKey(email, key string) ([]byte, string) {
	ac := v.avatars
	if ac == nil || key == "" {
		return nil, ""
	}
	img, uri, start := ac.lookupOrStartWithURI(key)
	if !start {
		return img, uri
	}
	go func() {
		defer ac.finishFetch(key)
		select {
		case ac.slots <- struct{}{}:
		case <-ac.ctx.Done():
			return
		}
		data, transient := ac.read(email, time.Now())
		<-ac.slots
		if ac.ctx.Err() != nil {
			return
		}
		if data == nil {
			if transient {
				ac.completeTransient(key)
			} else {
				ac.completeMissing(key)
			}
			return
		}
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			ac.completeMissing(key)
			return
		}
		if !ac.completeImage(key, data) {
			return
		}
		v.dispatch(func() {
			if v.closed {
				return
			}
			v.invalidate()
		})
	}()
	return nil, ""
}

// read returns the picture of email from the disk cache while fresh, else
// from GitHub or Gravatar, recording their answer; nil means there is none.
// transient is true when the lookup failed due to a non-404 error without a
// cached picture.
func (ac *avatarCache) read(email string, now time.Time) ([]byte, bool) {
	key := avatarHash(email)
	picture, missing := filepath.Join(ac.dir, key+".picture"), filepath.Join(ac.dir, key+".missing")
	// Earlier versions asked Gravatar alone; their answers are dropped.
	os.Remove(filepath.Join(ac.dir, key))
	os.Remove(filepath.Join(ac.dir, key+".none"))
	cached, _ := os.ReadFile(picture)
	if len(cached) > 0 {
		if _, _, err := image.DecodeConfig(bytes.NewReader(cached)); err != nil {
			os.Remove(picture)
			cached = nil
		}
	}
	if info, err := os.Stat(picture); err == nil && len(cached) > 0 && now.Sub(info.ModTime()) < avatarMaxAge {
		return cached, false
	}
	if info, err := os.Stat(missing); err == nil && now.Sub(info.ModTime()) < avatarMissingMaxAge {
		return nil, false
	}
	data, err := ac.download(email)
	switch {
	case errors.Is(err, errNoAvatar):
		os.Remove(picture)
		if os.MkdirAll(ac.dir, 0700) == nil {
			os.WriteFile(missing, nil, 0600)
		}
		return nil, false
	case err != nil:
		return cached, len(cached) == 0
	}
	os.Remove(missing)
	if os.MkdirAll(ac.dir, 0700) == nil {
		writeFileAtomic(picture, data)
	}
	return data, false
}

var errNoAvatar = errors.New("no avatar")

// download returns the picture of email from GitHub, else Gravatar,
// answering errNoAvatar only when both answered that there is none.
func (ac *avatarCache) download(email string) ([]byte, error) {
	data, githubErr := ac.downloadGitHub(email)
	if githubErr == nil {
		return data, nil
	}
	data, err := ac.fetch(fmt.Sprintf("%s%s?s=%d&d=404", ac.gravatar, avatarHash(email), avatarPixels))
	if err == nil || !errors.Is(err, errNoAvatar) || errors.Is(githubErr, errNoAvatar) {
		return data, err
	}
	return nil, githubErr
}

// downloadGitHub asks GitHub for the picture of the account email belongs
// to, answering errNoAvatar for its default picture.
func (ac *avatarCache) downloadGitHub(email string) ([]byte, error) {
	none, err := ac.githubNone()
	if err != nil {
		return nil, err
	}
	data, err := ac.fetch(ac.githubURL(email))
	if err == nil && bytes.Equal(data, none) {
		return nil, errNoAvatar
	}
	return data, err
}

// githubNone returns GitHub's default picture, reading it on first use.
func (ac *avatarCache) githubNone() ([]byte, error) {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	if ac.githubDefault == nil {
		data, err := ac.fetch(ac.githubURL(githubUnknownEmail))
		if err != nil {
			return nil, err
		}
		ac.githubDefault = data
	}
	return ac.githubDefault, nil
}

func (ac *avatarCache) githubURL(email string) string {
	return fmt.Sprintf("%s?email=%s&s=%d", ac.github, url.QueryEscape(strings.ToLower(strings.TrimSpace(email))), avatarPixels)
}

// fetch downloads the picture at address, answering errNoAvatar when the
// service has none.
func (ac *avatarCache) fetch(address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ac.ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := ac.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, errNoAvatar
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("avatar: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, avatarMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > avatarMaxBytes {
		return nil, errors.New("avatar: picture too large")
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil, fmt.Errorf("avatar: %w", err)
	}
	return data, nil
}

// writeFileAtomic replaces path with data, so a reader never sees a partial
// file.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".avatar-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// avatarStack shows the author's picture in front of up to two co-authors'
// pictures, each peeking out a little further to the right and ringed in
// the window's background to set it apart from the one behind.
func (v *View) avatarStack(cx *core.Scope, commit Commit, size core.Points) core.Node {
	co := commit.CoAuthors[:min(len(commit.CoAuthors), 2)]
	if len(co) == 0 {
		return v.avatarView(cx, commit.Author, commit.AuthorEmail, size)
	}
	colors := ui.ColorsOf(cx)
	step := size * 0.35
	ringed := func(name, email string, left core.Points) core.Node {
		return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(left), CornerRadius: size/2 + 1, BorderWidth: 1},
			StyleFunc: func() core.Style {
				return core.Style{BorderColor: colors.Background(), Background: colors.Background()}
			},
			Children: []core.Node{v.avatarView(cx, name, email, size)}}
	}
	// Absolute children paint in order, so the backmost comes first.
	var layers []core.Node
	for i := len(co) - 1; i >= 0; i-- {
		layers = append(layers, ringed(co[i].Name, co[i].Email, step*core.Points(i+1)))
	}
	layers = append(layers, ringed(commit.Author, commit.AuthorEmail, 0))
	return core.View{Style: core.Style{Width: core.Pt(size + step*core.Points(len(co)) + 2), Height: core.Pt(size + 2), FlexShrink: core.NoShrink}, Children: layers}
}

// avatarSourceURI builds a non-empty synthetic URI for ui.Avatar/base.Avatar
// (which mounts core.Image only when ImageSource.URI is non-empty) while
// platform image loaders decode ImageSource.Data directly.
func avatarSourceURI(email string, data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("avatar:%s:%x", avatarHash(email), sum[:8])
}

var (
	asciiInitials1 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	asciiInitials2 = func() string {
		var buf [26 * 26 * 2]byte
		pos := 0
		for a := byte('A'); a <= 'Z'; a++ {
			for b := byte('A'); b <= 'Z'; b++ {
				buf[pos] = a
				buf[pos+1] = b
				pos += 2
			}
		}
		return string(buf[:])
	}()
)

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
}

func upperASCII(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - ('a' - 'A')
	}
	return b
}

func formatInitials(r1 rune, hasSecond bool, r2 rune) string {
	u1 := unicode.ToUpper(r1)
	if !hasSecond {
		if u1 >= 'A' && u1 <= 'Z' {
			idx := int(u1 - 'A')
			return asciiInitials1[idx : idx+1]
		}
		var buf [utf8.UTFMax]byte
		n := utf8.EncodeRune(buf[:], u1)
		return string(buf[:n])
	}
	u2 := unicode.ToUpper(r2)
	if u1 >= 'A' && u1 <= 'Z' && u2 >= 'A' && u2 <= 'Z' {
		idx := (int(u1-'A')*26 + int(u2-'A')) * 2
		return asciiInitials2[idx : idx+2]
	}
	var buf [2 * utf8.UTFMax]byte
	n := utf8.EncodeRune(buf[:], u1)
	n += utf8.EncodeRune(buf[n:], u2)
	return string(buf[:n])
}

// avatarInitials matches base.Avatar's initials fallback: first letters of
// the first two words uppercased, or first two letters of a single cased word,
// or first rune of a caseless script.
func avatarInitials(name string) string {
	i := 0
	for i < len(name) {
		b := name[i]
		if b < utf8.RuneSelf {
			if !isASCIISpace(b) {
				break
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(name[i:])
		if !unicode.IsSpace(r) {
			break
		}
		i += sz
	}
	if i >= len(name) {
		return ""
	}
	var r1 rune
	var sz1 int
	if name[i] < utf8.RuneSelf {
		r1, sz1 = rune(name[i]), 1
	} else {
		r1, sz1 = utf8.DecodeRuneInString(name[i:])
	}
	i += sz1

	var r2 rune
	hasSecondInFirstWord := false
	if i < len(name) {
		var nr rune
		var nsz int
		if name[i] < utf8.RuneSelf {
			nr, nsz = rune(name[i]), 1
		} else {
			nr, nsz = utf8.DecodeRuneInString(name[i:])
		}
		isSpace := (nr < utf8.RuneSelf && isASCIISpace(byte(nr))) || (nr >= utf8.RuneSelf && unicode.IsSpace(nr))
		if !isSpace {
			r2 = nr
			hasSecondInFirstWord = true
			i += nsz
			for i < len(name) {
				b := name[i]
				if b < utf8.RuneSelf {
					if isASCIISpace(b) {
						break
					}
					i++
					continue
				}
				r, sz := utf8.DecodeRuneInString(name[i:])
				if unicode.IsSpace(r) {
					break
				}
				i += sz
			}
		}
	}
	// Skip whitespace between the first and second word.
	for i < len(name) {
		b := name[i]
		if b < utf8.RuneSelf {
			if !isASCIISpace(b) {
				return formatInitials(r1, true, rune(upperASCII(b)))
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(name[i:])
		if !unicode.IsSpace(r) {
			return formatInitials(r1, true, r)
		}
		i += sz
	}
	// Single word.
	useSecond := hasSecondInFirstWord && ((r1 >= 'A' && r1 <= 'Z') || (r1 >= 'a' && r1 <= 'z') || (r1 >= utf8.RuneSelf && (unicode.IsUpper(r1) || unicode.IsLower(r1))))
	return formatInitials(r1, useSecond, r2)
}

var alwaysHiddenA11y = func() bool { return true }

// reactiveAvatar renders an author avatar whose name and email update in place
// as a virtualized list cell is recycled, avoiding Dynamic view teardown on
// every author change.
func (v *View) reactiveAvatar(cx *core.Scope, nameFn, emailFn func() string, size core.Points) core.Node {
	d := size
	if d <= 0 {
		d = 32
	}
	fontSize := max(core.Points(8), 6+d*0.16)
	outerStyle := core.Style{
		Width: core.Pt(d), Height: core.Pt(d), FlexShrink: core.NoShrink,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		CornerRadius: d / 2, Background: core.ColorSurfaceHover,
		BorderColor: core.ColorSurface, Color: core.ColorText,
	}
	fallbackStyle := core.Style{
		Width: core.Pct(100), Height: core.Pct(100),
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		FontSize: fontSize, LineHeight: fontSize + 2, FontWeight: ui.Medium,
	}
	if v.avatars == nil {
		return core.View{
			Style: outerStyle, Role: core.RoleImage, LabelFunc: nameFn,
			Accessible: true,
			Children: []core.Node{
				core.View{
					Style:                       fallbackStyle,
					AccessibilityElementsHidden: alwaysHiddenA11y,
					Children: []core.Node{
						core.Text{ContentFunc: func() string { return avatarInitials(nameFn()) }},
					},
				},
			},
		}
	}
	src := core.NewMemoFunc(cx, func() core.ImageSource {
		v.track()
		email := emailFn()
		if strings.TrimSpace(email) == "" {
			return core.ImageSource{}
		}
		data, uri := v.avatarWithURIByKey(email, v.avatars.emailHash(email))
		if data == nil || uri == "" {
			return core.ImageSource{}
		}
		return core.ImageSource{URI: uri, Data: data}
	}, func(a, b core.ImageSource) bool {
		return a.URI == b.URI
	})
	loaded := core.NewSignal(cx, false)
	cx.Effect(func() {
		src.Get()
		cx.Untrack(func() { loaded.Set(false) })
	})
	fallback := core.Show{
		When: func() bool { return !loaded.Get() },
		Then: func(*core.Scope) core.Node {
			return core.View{
				Style:                       fallbackStyle,
				AccessibilityElementsHidden: alwaysHiddenA11y,
				Children: []core.Node{
					core.Text{ContentFunc: func() string { return avatarInitials(nameFn()) }},
				},
			}
		},
	}
	imgStyle := core.Style{
		Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0),
		Right: core.Pt(0), Bottom: core.Pt(0), CornerRadius: d / 2,
	}
	imageNode := core.Dynamic(func(*core.Scope) core.Node {
		s := src.Get()
		if s.URI == "" {
			return nil
		}
		return core.Image{
			Source:     s,
			ResizeMode: core.Cover,
			Style:      imgStyle,
			StyleFunc: func() core.Style {
				if loaded.Get() {
					return core.Style{Opacity: core.Alpha(1)}
				}
				return core.Style{Opacity: core.Alpha(0)}
			},
			ElementsHidden: true,
			OnLoad:         func(core.Size) { loaded.Set(true) },
			OnError:        func(error) { loaded.Set(false) },
		}
	})
	return core.View{
		Style: outerStyle, Role: core.RoleImage, LabelFunc: nameFn,
		Accessible: true,
		Children:   []core.Node{fallback, imageNode},
	}
}

// reactiveAvatarStack renders the commit author's avatar and up to two
// co-authors' avatars in fixed reactive slots so scrolling between single-author
// and co-authored commits never tears down or rebuilds native views.
func (v *View) reactiveAvatarStack(cx *core.Scope, at func() Commit, size core.Points) core.Node {
	colors := ui.ColorsOf(cx)
	step := size * 0.35
	coCount := core.NewMemo(cx, func() int { return min(len(at().CoAuthors), 2) })
	coSlot := func(idx int) core.Node {
		left := step * core.Points(idx+1)
		return core.View{
			Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(left), CornerRadius: size/2 + 1, BorderWidth: 1},
			StyleFunc: func() core.Style {
				if coCount.Get() <= idx {
					return core.Style{Display: core.DisplayNone}
				}
				return core.Style{BorderColor: colors.Background(), Background: colors.Background()}
			},
			Children: []core.Node{v.reactiveAvatar(cx,
				func() string {
					co := at().CoAuthors
					if idx < len(co) {
						return co[idx].Name
					}
					return ""
				},
				func() string {
					co := at().CoAuthors
					if idx < len(co) {
						return co[idx].Email
					}
					return ""
				},
				size,
			)},
		}
	}
	authorSlot := core.View{
		Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0)},
		StyleFunc: func() core.Style {
			if coCount.Get() == 0 {
				return core.Style{}
			}
			return core.Style{CornerRadius: size/2 + 1, BorderWidth: 1, BorderColor: colors.Background(), Background: colors.Background()}
		},
		Children: []core.Node{v.reactiveAvatar(cx, func() string { return at().Author }, func() string { return at().AuthorEmail }, size)},
	}
	return core.View{
		Style: core.Style{FlexShrink: core.NoShrink},
		StyleFunc: func() core.Style {
			n := coCount.Get()
			if n == 0 {
				return core.Style{Width: core.Pt(size), Height: core.Pt(size)}
			}
			return core.Style{Width: core.Pt(size + step*core.Points(n) + 2), Height: core.Pt(size + 2)}
		},
		// Absolute children paint in order, so the backmost co-author comes first.
		Children: []core.Node{coSlot(1), coSlot(0), authorSlot},
	}
}

// avatarView is a commit author's avatar, size wide, or their initials
// until it is read or when there is none.
func (v *View) avatarView(cx *core.Scope, name, email string, size core.Points) core.Node {
	if v.avatars == nil {
		return ui.Avatar{Name: name, Size: size, Style: core.Style{FlexShrink: core.NoShrink}}
	}
	var key string
	if strings.TrimSpace(email) != "" {
		key = v.avatars.emailHash(email)
	}
	picture := core.NewMemoFunc(cx, func() core.ImageSource {
		v.track()
		if key == "" {
			return core.ImageSource{}
		}
		data, uri := v.avatarWithURIByKey(email, key)
		if data == nil || uri == "" {
			return core.ImageSource{}
		}
		return core.ImageSource{URI: uri, Data: data}
	}, func(a, b core.ImageSource) bool {
		return a.URI == b.URI
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		src := picture.Get()
		a := ui.Avatar{Name: name, Size: size, Style: core.Style{FlexShrink: core.NoShrink}}
		if src.URI != "" {
			a.Image = src
		}
		return a
	})
}
