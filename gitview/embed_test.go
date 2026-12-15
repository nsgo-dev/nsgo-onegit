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
