package gitview

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	app.WaitUntil(5*time.Second, func() bool { return v.avatars.retry[aliceKey] })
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
