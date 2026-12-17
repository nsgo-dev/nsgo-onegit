package gitview_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo-onegit/gitview"
)

// TestEmbedInMinimalHost embeds the view through its public API in a host
// that supplies only Dispatch, as another NSGo app would, and shows a
// temporary repository's changes and history.
func TestEmbedInMinimalHost(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("a.txt", "1\n")
	run("add", ".")
	run("commit", "-q", "-m", "first embedded commit")
	write("embedded.txt", "new\n")

	var view *gitview.View
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		view = gitview.New(gitview.Options{Dispatch: cx.Post})
		view.Bind(cx)
		cx.Cleanup(view.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{view.ToolbarCompact(cx, nil), view.ToolbarUtilities(cx)}},
			view.Node(),
		}}
	}, nsgotest.Size(1000, 700))

	view.SetPath(repo)
	if view.Path() != repo {
		t.Fatalf("path %q", view.Path())
	}
	app.WaitUntil(10*time.Second, func() bool { return !view.Loading() })

	// Uncommitted changes replace the history once read, with the first
	// file's diff, in English by default.
	app.WaitFor("id:diff-rows >> text:/^new$/", 5*time.Second)
	if len(app.Query("text:embedded.txt")) == 0 {
		t.Fatal("changed file not listed")
	}
	app.Find("id:toolbar-fetch >> text:Fetch")

	app.Press("id:all-commits")
	app.WaitFor("id:history >> text:/^first embedded commit$/", 5*time.Second)
}

// TestEmbedToolbarOutsideNodeAndHideOptions verifies hosting patterns used by
// multi-tab apps such as Heron: ToolbarCompact without Stash, Dialogs mounted
// at the window root while Node is unmounted (and deduplicated once Node mounts),
// repository loading without Node, and HideCurrentChanges.
func TestEmbedToolbarOutsideNodeAndHideOptions(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	upstream := filepath.Join(base, "upstream.git")
	repo := filepath.Join(base, "work")
	runIn := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runIn(base, "init", "-q", "--bare", upstream)
	runIn(repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIn(repo, "add", ".")
	runIn(repo, "commit", "-q", "-m", "initial commit")
	runIn(repo, "remote", "add", "origin", upstream)
	runIn(repo, "push", "-q", "-u", "origin", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIn(repo, "commit", "-q", "-am", "ahead commit")
	// Add an uncommitted file to verify HideCurrentChanges keeps the view on history.
	if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var view *gitview.View
	var showGitTab *core.Signal[bool]
	var post func(func())
	var hostMod1 int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		post = cx.Post
		showGitTab = core.NewSignal(cx, false)
		toasts := ui.NewToaster(cx)
		cx.OnKey("mod+1", func() { hostMod1++ })
		view = gitview.New(gitview.Options{
			Dispatch:           cx.Post,
			Toaster:            toasts,
			HideToolbarStash:   true,
			HideCurrentChanges: true,
			CompactCommitRows:  true,
		})
		view.Bind(cx)
		cx.Cleanup(view.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
				view.ToolbarCompact(cx, nil),
				view.ToolbarUtilities(cx),
			}},
			core.Show{
				When: showGitTab.Get,
				Then: func(*core.Scope) core.Node { return view.Node() },
			},
			view.Dialogs(),
			ui.Toasts{Toaster: toasts},
		}}
	}, nsgotest.Size(1000, 700))

	// Load repository while View.Node() is NOT mounted.
	view.SetPath(repo)
	app.WaitUntil(10*time.Second, func() bool { return !view.Loading() })

	// Toolbar has Fetch/Pull/Push with ahead count 1, and no Stash button.
	app.Find("id:toolbar-fetch >> text:Fetch")
	app.Find("id:toolbar-pull >> text:Pull")
	app.WaitFor("id:toolbar-push >> text:1", 5*time.Second)
	if app.Exists("id:toolbar-stash") {
		t.Fatal("toolbar-stash should be hidden when HideToolbarStash is true")
	}

	// Opening Fetch dialog works while View.Node() is not mounted.
	app.Press("id:toolbar-fetch")
	app.WaitFor("id:sync-dialog >> id:confirm", 5*time.Second)
	app.WaitUntil(5*time.Second, func() bool {
		return !app.Find("id:sync-dialog >> id:confirm").Props.Disabled
	})
	app.Press("id:sync-dialog >> id:confirm")
	app.WaitUntil(10*time.Second, func() bool {
		return !app.Exists("id:sync-dialog") && !view.Loading() && !app.Find("id:toolbar-fetch").Props.Disabled
	})

	// Mounting View.Node() (switching to Git tab) hides current-changes and keeps history visible.
	post(func() { showGitTab.Set(true) })
	app.Settle()
	app.WaitFor("id:history >> text:/^ahead commit$/", 5*time.Second)
	if app.Exists("id:current-changes") {
		t.Fatal("current-changes row should be hidden when HideCurrentChanges is true")
	}

	// mod+1 is not intercepted by gitview when HideCurrentChanges is true, so the host receives it.
	app.Key("mod+1")
	if hostMod1 != 1 {
		t.Fatalf("host mod+1 count = %d, want 1", hostMod1)
	}

	// Opening Fetch while both Dialogs() and Node() are mounted opens only one dialog.
	app.Press("id:toolbar-fetch")
	app.WaitFor("id:sync-dialog", 5*time.Second)
	if got := len(app.Query("id:sync-dialog")); got != 1 {
		t.Fatalf("sync-dialog count = %d, want 1", got)
	}
	app.Press("id:sync-dialog >> id:cancel")
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:sync-dialog") })
}
