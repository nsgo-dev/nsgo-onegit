package gitview

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func testPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testWebP is a valid 1x1 lossless WebP image.
func testWebP(t *testing.T) []byte {
	t.Helper()
	const b64 = "UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA="
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func findImageChild(v *nsgotest.View) *nsgotest.View {
	for _, ch := range v.Children {
		if ch.Kind == nsgotest.KindImage {
			return ch
		}
		if found := findImageChild(ch); found != nil {
			return found
		}
	}
	return nil
}

func TestAvatarCacheFetchFallbackAndDiskCache(t *testing.T) {
	ghDefault := testPNG(t, color.RGBA{R: 100, G: 100, B: 100, A: 255})
	alicePNG := testPNG(t, color.RGBA{R: 220, G: 40, B: 40, A: 255})
	noreplyPNG := testPNG(t, color.RGBA{R: 40, G: 180, B: 60, A: 255})
	gravWebP := testWebP(t)

	var ghHits, gravHits atomic.Int32
	var failTransient atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/github":
			ghHits.Add(1)
			email := r.URL.Query().Get("email")
			if failTransient.Load() && email != githubUnknownEmail {
				http.Error(w, "temporary error", http.StatusServiceUnavailable)
				return
			}
			switch email {
			case "alice@example.com":
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(alicePNG)
			case "12345+bob@users.noreply.github.com":
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(noreplyPNG)
			default:
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(ghDefault)
			}
		case strings.HasPrefix(r.URL.Path, "/gravatar/"):
			gravHits.Add(1)
			if failTransient.Load() {
				http.Error(w, "temporary error", http.StatusServiceUnavailable)
				return
			}
			hash := strings.TrimPrefix(r.URL.Path, "/gravatar/")
			if hash == avatarHash("grav@example.com") {
				w.Header().Set("Content-Type", "image/webp")
				_, _ = w.Write(gravWebP)
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := tempDir(t)
	ac := newAvatarCache(dir)
	defer ac.close()
	ac.github = srv.URL + "/github"
	ac.gravatar = srv.URL + "/gravatar/"
	ac.client = srv.Client()

	now := time.Now()

	// Regular email fetches from GitHub and caches on disk.
	got, transient := ac.read("alice@example.com", now)
	if transient || !bytes.Equal(got, alicePNG) {
		t.Fatalf("alice avatar = len %d transient=%v, want alicePNG", len(got), transient)
	}
	// Uppercase / padded form hits the fresh disk cache without hitting HTTP again.
	before := ghHits.Load()
	got, transient = ac.read("  ALICE@Example.COM ", now)
	if transient || !bytes.Equal(got, alicePNG) {
		t.Fatalf("cached alice avatar = len %d transient=%v", len(got), transient)
	}
	if ghHits.Load() != before {
		t.Fatalf("expected disk cache hit, got %d extra GitHub requests", ghHits.Load()-before)
	}

	// GitHub noreply email with '+' resolves properly.
	got, transient = ac.read("12345+Bob@users.noreply.github.com", now)
	if transient || !bytes.Equal(got, noreplyPNG) {
		t.Fatalf("noreply avatar = len %d transient=%v, want noreplyPNG", len(got), transient)
	}

	// GitHub default silhouette falls back to Gravatar (including WebP decoding).
	got, transient = ac.read("grav@example.com", now)
	if transient || !bytes.Equal(got, gravWebP) {
		t.Fatalf("gravatar webp avatar = len %d transient=%v, want gravWebP", len(got), transient)
	}

	// Missing on both GitHub and Gravatar writes .missing and skips repeat requests.
	got, transient = ac.read("nobody-here@example.com", now)
	if got != nil || transient {
		t.Fatalf("missing avatar = len %d transient=%v, want nil, false", len(got), transient)
	}
	ghBefore, gravBefore := ghHits.Load(), gravHits.Load()
	got, transient = ac.read("nobody-here@example.com", now)
	if got != nil || transient || ghHits.Load() != ghBefore || gravHits.Load() != gravBefore {
		t.Fatalf("expected cached .missing hit, got data=%v transient=%v gh+=%d grav+=%d",
			got != nil, transient, ghHits.Load()-ghBefore, gravHits.Load()-gravBefore)
	}

	// Corrupt .picture on disk is discarded and re-downloaded.
	alicePic := filepath.Join(dir, avatarHash("alice@example.com")+".picture")
	if err := os.WriteFile(alicePic, []byte("not-an-image"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, transient = ac.read("alice@example.com", now)
	if transient || !bytes.Equal(got, alicePNG) {
		t.Fatalf("corrupt cache recovery = len %d transient=%v, want alicePNG", len(got), transient)
	}

	// Transient error with no cache reports transient=true and does not write .missing.
	failTransient.Store(true)
	got, transient = ac.read("flaky@example.com", now)
	if got != nil || !transient {
		t.Fatalf("transient uncached = len %d transient=%v, want nil, true", len(got), transient)
	}
	if _, err := os.Stat(filepath.Join(dir, avatarHash("flaky@example.com")+".missing")); !os.IsNotExist(err) {
		t.Fatalf("transient failure should not write .missing, err=%v", err)
	}
	// Stale cache stays usable when both services fail transiently.
	staleTime := now.Add(avatarMaxAge + time.Hour)
	got, transient = ac.read("alice@example.com", staleTime)
	if transient || !bytes.Equal(got, alicePNG) {
		t.Fatalf("stale fallback = len %d transient=%v, want alicePNG", len(got), transient)
	}
}

func TestViewAvatarRenderingAndRemoteHost(t *testing.T) {
	repo, err := filepath.EvalSymlinks(tempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	run := func(env []string, args ...string) {
		t.Helper()
		g := Git{}.withEnv(env...)
		if _, err := g.Run(repo, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	authorEnv := []string{
		"GIT_AUTHOR_NAME=Alice Example",
		"GIT_AUTHOR_EMAIL=alice@example.com",
		"GIT_COMMITTER_NAME=Alice Example",
		"GIT_COMMITTER_EMAIL=alice@example.com",
	}
	run(authorEnv, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(authorEnv, "add", ".")
	run(authorEnv, "commit", "-q", "-m", "avatar test commit\n\nCo-authored-by: Bob Coauthor <12345+bob@users.noreply.github.com>")

	ghDefault := testPNG(t, color.RGBA{R: 90, G: 90, B: 90, A: 255})
	alicePNG := testPNG(t, color.RGBA{R: 200, G: 30, B: 30, A: 255})
	bobPNG := testPNG(t, color.RGBA{R: 30, G: 120, B: 220, A: 255})

	gate := make(chan struct{})
	var failAlice atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-gate
		if r.URL.Path != "/github" {
			http.NotFound(w, r)
			return
		}
		email := r.URL.Query().Get("email")
		if email == "alice@example.com" && failAlice.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		switch email {
		case "alice@example.com":
			_, _ = w.Write(alicePNG)
		case "12345+bob@users.noreply.github.com":
			_, _ = w.Write(bobPNG)
		default:
			_, _ = w.Write(ghDefault)
		}
	}))
	defer srv.Close()

	avatarDir := filepath.Join(tempDir(t), "avatars")
	fh := newFakeHost(t, repo)
	var v *View
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch:  cx.Post,
			Host:      fh,
			AvatarDir: avatarDir,
		})
		v.avatars.github = srv.URL + "/github"
		v.avatars.gravatar = srv.URL + "/gravatar/"
		v.avatars.client = srv.Client()
		cx.Cleanup(v.Close)
		return v.Node()
	}, nsgotest.Size(1000, 700))

	// First fail Alice transiently while Bob succeeds, to verify Reload retries transient failures.
	failAlice.Store(true)
	v.SetPath(`V:\work\repo`)
	app.WaitUntil(5*time.Second, func() bool { return !v.Loading() && len(v.repo.commits) == 1 })

	// Before the server responds, initials show and no image is mounted yet.
	app.WaitFor("id:history >> role:image Alice Example", time.Second)
	aliceAvatar := app.Find("id:history >> role:image Alice Example")
	if img := findImageChild(aliceAvatar); img != nil {
		t.Fatalf("expected no mounted image before fetch completes, got %+v", img.Image.Source)
	}
	app.Find("id:history >> text:AE")

	// Release server responses: Bob succeeds, Alice fails transiently.
	close(gate)
	app.WaitUntil(5*time.Second, func() bool {
		bobAvatar := app.Find("id:history >> role:image Bob Coauthor")
		return findImageChild(bobAvatar) != nil
	})
	bobImg := findImageChild(app.Find("id:history >> role:image Bob Coauthor"))
	if bobImg.Image.Source.URI == "" || !bytes.Equal(bobImg.Image.Source.Data, bobPNG) {
		t.Fatalf("bob image source = URI %q len=%d, want non-empty URI and bobPNG", bobImg.Image.Source.URI, len(bobImg.Image.Source.Data))
	}
	// Wait until Alice's transient failure is recorded, then recover and Reload.
	aliceKey := avatarHash("alice@example.com")
	app.WaitUntil(5*time.Second, func() bool { return v.avatars.needsRetry(aliceKey) })
	failAlice.Store(false)
	v.Reload()

	// Alice's avatar now mounts a core.Image with non-empty URI and PNG bytes.
	app.WaitUntil(5*time.Second, func() bool {
		return findImageChild(app.Find("id:history >> role:image Alice Example")) != nil
	})
	aliceImg := findImageChild(app.Find("id:history >> role:image Alice Example"))
	if aliceImg.Image.Source.URI == "" || !bytes.Equal(aliceImg.Image.Source.Data, alicePNG) {
		t.Fatalf("alice image source = URI %q len=%d, want non-empty URI and alicePNG", aliceImg.Image.Source.URI, len(aliceImg.Image.Source.Data))
	}
	// Simulating native image decode completion hides the initials fallback.
	app.Load("view:"+strconv.Itoa(int(aliceImg.ID)), core.Size{Width: 64, Height: 64})
	if app.Exists("id:history >> text:AE") {
		t.Fatal("initials fallback still shown after avatar image loaded")
	}

	// Expanding the commit details panel renders both author and co-author avatars there too.
	app.Press("id:toggle-details")
	app.WaitFor("id:commit-message-pane", time.Second)
	detailAlice := app.Find("id:commit-message-pane >> role:image Alice Example")
	detailImg := findImageChild(detailAlice)
	if detailImg == nil || detailImg.Image.Source.URI == "" || !bytes.Equal(detailImg.Image.Source.Data, alicePNG) {
		t.Fatalf("detail alice avatar image = %+v, want mounted image with URI and alicePNG", detailImg)
	}
	app.Load("view:"+strconv.Itoa(int(detailImg.ID)), core.Size{Width: 64, Height: 64})
	if app.Exists("id:commit-message-pane >> text:AE") {
		t.Fatal("detail initials fallback still shown after avatar image loaded")
	}
	detailBob := app.Find("id:commit-message-pane >> role:image Bob Coauthor")
	detailBobImg := findImageChild(detailBob)
	if detailBobImg == nil || detailBobImg.Image.Source.URI == "" || !bytes.Equal(detailBobImg.Image.Source.Data, bobPNG) {
		t.Fatalf("detail bob avatar image = %+v, want mounted image with URI and bobPNG", detailBobImg)
	}
}

func assertAvatarCacheInvariants(t *testing.T, ac *avatarCache) {
	t.Helper()
	ac.cacheMu.Lock()
	defer ac.cacheMu.Unlock()
	if len(ac.images) != ac.order.Len() {
		t.Fatalf("images len %d != order len %d", len(ac.images), ac.order.Len())
	}
	if ac.maxEntries > 0 && len(ac.images) > ac.maxEntries {
		t.Fatalf("images len %d exceeds maxEntries %d", len(ac.images), ac.maxEntries)
	}
	sum := 0
	for elem := ac.order.Front(); elem != nil; elem = elem.Next() {
		entry := elem.Value.(*avatarEntry)
		if ac.images[entry.key] != elem {
			t.Fatalf("order element for %q does not match images map", entry.key)
		}
		sum += len(entry.data)
	}
	if sum != ac.totalBytes {
		t.Fatalf("totalBytes = %d, want %d", ac.totalBytes, sum)
	}
	if ac.maxBytes > 0 && ac.totalBytes > ac.maxBytes {
		t.Fatalf("totalBytes %d exceeds maxBytes %d", ac.totalBytes, ac.maxBytes)
	}
	for key := range ac.retry {
		if _, ok := ac.images[key]; !ok {
			t.Fatalf("retry contains evicted key %q", key)
		}
	}
}

func TestAvatarCacheLRUEntryCap(t *testing.T) {
	ac := newAvatarCache(tempDir(t))
	defer ac.close()

	if ac.maxEntries != avatarCacheMaxEntries || ac.maxBytes != avatarCacheMaxBytes {
		t.Fatalf("default limits = (%d, %d), want (%d, %d)",
			ac.maxEntries, ac.maxBytes, avatarCacheMaxEntries, avatarCacheMaxBytes)
	}

	ac.maxEntries = 3
	ac.maxBytes = 0

	d1, d2, d3, d4 := []byte("img1"), []byte("img2"), []byte("img3"), []byte("img4")
	ac.put("k1", d1)
	ac.put("k2", d2)
	ac.put("k3", d3)
	assertAvatarCacheInvariants(t, ac)

	// Touch k1 so k2 becomes the least recently used entry.
	got, ok := ac.get("k1")
	if !ok || !bytes.Equal(got, d1) {
		t.Fatalf("get(k1) = (%q, %v), want (%q, true)", got, ok, d1)
	}

	// Inserting k4 evicts k2 while retaining k1, k3, and k4.
	ac.put("k4", d4)
	assertAvatarCacheInvariants(t, ac)
	if _, ok := ac.get("k2"); ok {
		t.Fatal("expected k2 to be evicted as least recently used")
	}
	for k, want := range map[string][]byte{"k1": d1, "k3": d3, "k4": d4} {
		got, ok := ac.get(k)
		if !ok || !bytes.Equal(got, want) {
			t.Fatalf("get(%s) = (%q, %v), want (%q, true)", k, got, ok, want)
		}
	}

	// Evicting a transient-failure key also drops it from retry.
	ac.maxEntries = 2
	ac.put("keep", []byte("ok"))
	if _, start := ac.lookupOrStart("flaky"); !start {
		t.Fatal("expected flaky to start fetch")
	}
	ac.completeTransient("flaky")
	if !ac.needsRetry("flaky") {
		t.Fatal("expected flaky to be marked for retry")
	}
	// Promote keep so flaky becomes LRU, then insert another entry to evict flaky.
	ac.get("keep")
	ac.put("fresh", []byte("new"))
	assertAvatarCacheInvariants(t, ac)
	if ac.needsRetry("flaky") {
		t.Fatal("expected evicted flaky key to be removed from retry")
	}

	// clearRetry removes retry entries while keeping loaded images.
	if _, start := ac.lookupOrStart("flaky2"); !start {
		t.Fatal("expected flaky2 to start fetch")
	}
	ac.completeTransient("flaky2")
	ac.clearRetry()
	assertAvatarCacheInvariants(t, ac)
	if ac.needsRetry("flaky2") {
		t.Fatal("expected flaky2 to be cleared from retry")
	}
	if _, ok := ac.get("flaky2"); ok {
		t.Fatal("expected flaky2 to be deleted from cache on clearRetry")
	}
	if got, ok := ac.get("fresh"); !ok || !bytes.Equal(got, []byte("new")) {
		t.Fatalf("fresh should remain cached after clearRetry, got (%q, %v)", got, ok)
	}
}

func TestAvatarCacheLRUByteCap(t *testing.T) {
	ac := newAvatarCache(tempDir(t))
	defer ac.close()
	ac.maxEntries = 10
	ac.maxBytes = 100

	b40a := bytes.Repeat([]byte("a"), 40)
	b40b := bytes.Repeat([]byte("b"), 40)
	b50c := bytes.Repeat([]byte("c"), 50)
	b95d := bytes.Repeat([]byte("d"), 95)
	b150 := bytes.Repeat([]byte("x"), 150)

	ac.put("a", b40a)
	ac.put("b", b40b)
	assertAvatarCacheInvariants(t, ac)

	// Access a so b is LRU, then insert 50B -> total 130B > 100B evicts b.
	if _, ok := ac.get("a"); !ok {
		t.Fatal("expected a in cache")
	}
	ac.put("c", b50c)
	assertAvatarCacheInvariants(t, ac)
	if _, ok := ac.get("b"); ok {
		t.Fatal("expected b to be evicted to satisfy byte budget")
	}
	if _, ok := ac.get("a"); !ok {
		t.Fatal("expected recently used a to stay cached")
	}
	if _, ok := ac.get("c"); !ok {
		t.Fatal("expected c to stay cached")
	}

	// Inserting 95B evicts multiple LRU entries so totalBytes stays <= 100.
	ac.put("d", b95d)
	assertAvatarCacheInvariants(t, ac)
	if _, ok := ac.get("a"); ok {
		t.Fatal("expected a to be evicted for d")
	}
	if _, ok := ac.get("c"); ok {
		t.Fatal("expected c to be evicted for d")
	}
	if got, ok := ac.get("d"); !ok || !bytes.Equal(got, b95d) {
		t.Fatalf("get(d) = (len %d, %v), want 95B", len(got), ok)
	}

	// Single entry larger than maxBytes is not stored and preserves existing entries.
	if ac.put("huge", b150) {
		t.Fatal("expected oversized entry not to be stored")
	}
	assertAvatarCacheInvariants(t, ac)
	if _, ok := ac.get("huge"); ok {
		t.Fatal("expected oversized entry to be absent")
	}
	if _, ok := ac.get("d"); !ok {
		t.Fatal("expected d to remain when oversized entry is rejected")
	}

	// Replacing an existing entry updates totalBytes accurately.
	ac.put("d", bytes.Repeat([]byte("d"), 20))
	assertAvatarCacheInvariants(t, ac)
	ac.cacheMu.Lock()
	gotBytes := ac.totalBytes
	ac.cacheMu.Unlock()
	if gotBytes != 20 {
		t.Fatalf("totalBytes after shrink = %d, want 20", gotBytes)
	}
}

func TestAvatarCacheConcurrentLRU(t *testing.T) {
	ac := newAvatarCache(tempDir(t))
	defer ac.close()
	ac.maxEntries = 16
	ac.maxBytes = 1024

	const workers = 8
	const iters = 200
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range iters {
				key := fmt.Sprintf("user-%d", (id*31+i)%64)
				_, start := ac.lookupOrStart(key)
				if start {
					switch i % 3 {
					case 0:
						payload := bytes.Repeat([]byte{byte(i)}, 32+(i%96))
						ac.completeImage(key, payload)
					case 1:
						ac.completeMissing(key)
					default:
						ac.completeTransient(key)
					}
				}
				ac.get(key)
				_ = ac.needsRetry(key)
				if i%25 == 0 {
					ac.clearRetry()
				}
			}
		}(w)
	}
	wg.Wait()

	assertAvatarCacheInvariants(t, ac)
	ac.cacheMu.Lock()
	inFlight := len(ac.inFlight)
	ac.cacheMu.Unlock()
	if inFlight != 0 {
		t.Fatalf("inFlight = %d after workers finished, want 0", inFlight)
	}
}

func TestViewAvatarEvictionRefetchesFromDiskAndDeduplicatesInFlight(t *testing.T) {
	ghDefault := testPNG(t, color.RGBA{R: 90, G: 90, B: 90, A: 255})
	alicePNG := testPNG(t, color.RGBA{R: 220, G: 40, B: 40, A: 255})
	bobPNG := testPNG(t, color.RGBA{R: 40, G: 180, B: 60, A: 255})
	charliePNG := testPNG(t, color.RGBA{R: 40, G: 80, B: 220, A: 255})

	var mu sync.Mutex
	hits := map[string]int{}
	slowGate := make(chan struct{})
	slowStarted := make(chan struct{}, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/github" {
			http.NotFound(w, r)
			return
		}
		email := r.URL.Query().Get("email")
		mu.Lock()
		hits[email]++
		mu.Unlock()
		if email == "slow@example.com" {
			select {
			case slowStarted <- struct{}{}:
			default:
			}
			<-slowGate
		}
		w.Header().Set("Content-Type", "image/png")
		switch email {
		case "alice@example.com":
			_, _ = w.Write(alicePNG)
		case "bob@example.com":
			_, _ = w.Write(bobPNG)
		case "charlie@example.com", "slow@example.com":
			_, _ = w.Write(charliePNG)
		default:
			_, _ = w.Write(ghDefault)
		}
	}))
	defer srv.Close()

	var dispatchCount atomic.Int32
	v := New(Options{
		Dispatch:  func(fn func()) { dispatchCount.Add(1) },
		AvatarDir: tempDir(t),
	})
	defer v.Close()
	v.avatars.github = srv.URL + "/github"
	v.avatars.gravatar = srv.URL + "/gravatar/"
	v.avatars.client = srv.Client()
	v.avatars.maxEntries = 2

	waitAvatar := func(email string, want []byte) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if got := v.avatar(email); bytes.Equal(got, want) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for avatar %s", email)
	}

	// Populate Alice and Bob (fills maxEntries = 2).
	waitAvatar("alice@example.com", alicePNG)
	waitAvatar("bob@example.com", bobPNG)

	// Touch Alice so Bob is LRU, then fetch Charlie -> Bob is evicted from memory.
	if got := v.avatar("alice@example.com"); !bytes.Equal(got, alicePNG) {
		t.Fatalf("expected Alice cache hit, got len=%d", len(got))
	}
	waitAvatar("charlie@example.com", charliePNG)
	assertAvatarCacheInvariants(t, v.avatars)
	if _, ok := v.avatars.get(avatarHash("bob@example.com")); ok {
		t.Fatal("expected Bob to be evicted from memory cache")
	}

	// Re-requesting Bob reloads from the disk cache without another HTTP hit.
	mu.Lock()
	bobHitsBefore := hits["bob@example.com"]
	mu.Unlock()
	waitAvatar("bob@example.com", bobPNG)
	mu.Lock()
	bobHitsAfter := hits["bob@example.com"]
	mu.Unlock()
	if bobHitsAfter != bobHitsBefore {
		t.Fatalf("expected evicted Bob to reload from disk, got %d extra HTTP hits", bobHitsAfter-bobHitsBefore)
	}

	// Evicting an in-flight key does not trigger duplicate concurrent fetches.
	v.avatar("slow@example.com")
	select {
	case <-slowStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for slow fetch to start")
	}
	// Fill cache with Alice and Charlie to evict slow's placeholder while in-flight.
	waitAvatar("alice@example.com", alicePNG)
	waitAvatar("charlie@example.com", charliePNG)
	// Calling v.avatar again for slow while still in-flight must not start a second request.
	if got := v.avatar("slow@example.com"); got != nil {
		t.Fatalf("expected nil while slow is in-flight, got len=%d", len(got))
	}
	close(slowGate)
	waitAvatar("slow@example.com", charliePNG)

	mu.Lock()
	slowHits := hits["slow@example.com"]
	mu.Unlock()
	if slowHits != 1 {
		t.Fatalf("slow HTTP hits = %d, want 1", slowHits)
	}
	if dispatchCount.Load() == 0 {
		t.Fatal("expected avatar loads to dispatch view invalidations")
	}
	assertAvatarCacheInvariants(t, v.avatars)
}
