package gitview

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHistoryBottomPanelDockedLayoutAndInteraction(t *testing.T) {
	repo := tempDir(t)
	g := Git{}.withEnv("GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	run := func(args ...string) {
		t.Helper()
		if _, err := g.Run(repo, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	run("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "first commit")
	firstHash, err := g.Run(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("commit", "-q", "-am", "second commit")
	secondHash, err := g.Run(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	var v *View
	var saved State
	var saves int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch: cx.Post,
			Host:     envHost(g),
			OnState: func(st State) {
				saved = st
				saves++
			},
		})
		cx.Cleanup(v.Close)
		return v.Node()
	}, nsgotest.Size(1000, 700))

	v.SetPath(repo)
	app.WaitUntil(5*time.Second, func() bool { return !v.Loading() && len(v.repo.commits) == 2 })

	// Default state: collapsed, header row visible, body hidden, no auto-expand on load.
	if v.history.open {
		t.Fatal("details panel should start collapsed by default")
	}
	if v.history.selected != secondHash {
		t.Fatalf("initial selected = %q, want %q", v.history.selected, secondHash)
	}
	detailsCollapsed := app.Find("id:commit-details")
	header := app.Find("id:commit-details-header")
	toggle := app.Find("id:toggle-details")
	app.Find("id:detail-tabs")
	if app.Exists("id:commit-message-pane") {
		t.Fatal("commit details body should be hidden while collapsed")
	}
	if toggle.Props.Label != "Expand details" {
		t.Fatalf("collapsed toggle label = %q, want %q", toggle.Props.Label, "Expand details")
	}

	// Docked layout check (collapsed): details sits below the list without overlap and only takes header height.
	listCollapsedFrame := app.Find("id:history").Frame
	detailsCollapsedFrame := detailsCollapsed.Frame
	headerFrame := header.Frame
	if detailsCollapsedFrame.Origin.Y < listCollapsedFrame.Origin.Y+listCollapsedFrame.Size.Height {
		t.Fatalf("collapsed details overlaps list: list=%+v details=%+v", listCollapsedFrame, detailsCollapsedFrame)
	}
	if detailsCollapsedFrame.Size.Height > headerFrame.Size.Height+2 {
		t.Fatalf("collapsed details height = %v, want header height %v", detailsCollapsedFrame.Size.Height, headerFrame.Size.Height)
	}

	// Selecting another commit does NOT auto-expand the panel.
	app.Press(commitRow("first commit"))
	app.WaitUntil(2*time.Second, func() bool { return v.history.selected == firstHash })
	if v.history.open || app.Exists("id:commit-message-pane") {
		t.Fatal("selecting a commit must not auto-expand the bottom panel")
	}

	// Jumping to HEAD with mod+0 does NOT auto-expand the panel.
	app.Key("mod+0")
	app.WaitUntil(2*time.Second, func() bool { return v.history.selected == secondHash })
	if v.history.open {
		t.Fatal("mod+0 must not auto-expand the bottom panel")
	}

	// Activating a commit opens checkout without auto-expanding the bottom panel.
	v.activateCommit(v.repo.commits[0])
	app.Settle()
	if v.history.open {
		t.Fatal("activating a commit must not auto-expand the bottom panel")
	}
	if v.action.open {
		v.action.open = false
		v.invalidate()
		app.Settle()
	}

	// Switching tabs while collapsed keeps the panel collapsed.
	app.Press("role:tab Changes")
	if v.history.detail != detailChanges || v.history.open {
		t.Fatalf("tab click while collapsed: detail=%d open=%v, want detailChanges, false", v.history.detail, v.history.open)
	}

	// Clicking the right-side toggle button expands the panel, loads the active tab and persists DetailsOpen.
	app.Press("id:toggle-details")
	app.WaitUntil(2*time.Second, func() bool { return v.history.open && v.history.changes.loaded && !v.history.changes.loading })
	if !saved.DetailsOpen || saves == 0 {
		t.Fatalf("DetailsOpen not persisted: saved=%+v saves=%d", saved, saves)
	}
	if got := app.Find("id:toggle-details").Props.Label; got != "Collapse details" {
		t.Fatalf("expanded toggle label = %q, want %q", got, "Collapse details")
	}

	// Docked layout check (expanded): details still sits strictly below list, and list height shrunk.
	listExpandedFrame := app.Find("id:history").Frame
	detailsExpandedFrame := app.Find("id:commit-details").Frame
	if detailsExpandedFrame.Origin.Y < listExpandedFrame.Origin.Y+listExpandedFrame.Size.Height {
		t.Fatalf("expanded details overlaps list: list=%+v details=%+v", listExpandedFrame, detailsExpandedFrame)
	}
	if detailsExpandedFrame.Size.Height < historyPanelMinHeight {
		t.Fatalf("expanded details height = %v, want >= %v", detailsExpandedFrame.Size.Height, historyPanelMinHeight)
	}
	if listExpandedFrame.Size.Height >= listCollapsedFrame.Size.Height {
		t.Fatalf("docked list height did not shrink when expanded: collapsed=%v expanded=%v", listCollapsedFrame.Size.Height, listExpandedFrame.Size.Height)
	}

	// Selecting another commit while expanded keeps the panel expanded and updates its content.
	app.Press("role:tab Commit")
	app.WaitFor("id:commit-message-pane", time.Second)
	app.Press(commitRow("first commit"))
	app.WaitUntil(2*time.Second, func() bool { return v.history.selected == firstHash })
	if !v.history.open {
		t.Fatal("selecting a commit while expanded should keep the bottom panel expanded")
	}
	app.Find("id:commit-message-pane >> text:first commit")

	// Clicking toggle again collapses back to header-only and persists DetailsOpen=false.
	app.Press("id:toggle-details")
	if v.history.open || saved.DetailsOpen {
		t.Fatalf("toggle collapse failed: open=%v saved=%v", v.history.open, saved.DetailsOpen)
	}
	if app.Exists("id:commit-message-pane") {
		t.Fatal("details body still mounted after collapse")
	}
	app.Find("id:commit-details-header")
	app.Find("id:toggle-details")

	// Keyboard shortcuts: mod+shift+d expands, escape collapses.
	app.Key("mod+shift+d")
	if !v.history.open || !saved.DetailsOpen {
		t.Fatalf("mod+shift+d failed to expand: open=%v saved=%v", v.history.open, saved.DetailsOpen)
	}
	app.Key("escape")
	if v.history.open || saved.DetailsOpen {
		t.Fatalf("escape failed to collapse: open=%v saved=%v", v.history.open, saved.DetailsOpen)
	}

	// Persisted State restores DetailsOpen and DetailsHeight on a new View.
	var v2 *View
	app2 := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v2 = New(Options{
			Dispatch: cx.Post,
			Host:     envHost(g),
			State:    State{DetailsOpen: true, DetailsHeight: 240},
		})
		cx.Cleanup(v2.Close)
		return v2.Node()
	}, nsgotest.Size(1000, 700))
	v2.SetPath(repo)
	app2.WaitUntil(5*time.Second, func() bool { return !v2.Loading() && len(v2.repo.commits) == 2 })
	app2.WaitFor("id:commit-message-pane", time.Second)
	if !v2.history.open {
		t.Fatal("restored View should start expanded when State.DetailsOpen is true")
	}
	if got := app2.Find("id:commit-details").Frame.Size.Height; got != 240 {
		t.Fatalf("restored details height = %v, want 240", got)
	}
}
