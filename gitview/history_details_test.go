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
	if headerFrame.Size.Height > 36 {
		t.Fatalf("details header height = %v, want compact <= 36", headerFrame.Size.Height)
	}
	if header.Style.Cursor == core.CursorRowResize {
		t.Fatalf("collapsed header cursor = %v, must not be row-resize", header.Style.Cursor)
	}
	if app.Exists("id:commit-details-splitter") {
		t.Fatal("commit-details-splitter should not be mounted while collapsed")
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

	// Expanded cursor and resize: header and tabs keep default cursor; only the thin splitter edge has row-resize.
	if got := app.Find("id:commit-details-header").Style.Cursor; got == core.CursorRowResize {
		t.Fatalf("expanded header cursor = %v, must not be row-resize", got)
	}
	if got := app.Find("id:detail-tabs").Style.Cursor; got == core.CursorRowResize {
		t.Fatalf("detail tabs cursor = %v, must not be row-resize", got)
	}
	splitter := app.Find("id:commit-details-splitter")
	if splitter.Style.Cursor != core.CursorRowResize {
		t.Fatalf("splitter cursor = %v, want %v", splitter.Style.Cursor, core.CursorRowResize)
	}
	if splitter.Frame.Size.Height > 6 {
		t.Fatalf("splitter height = %v, want thin edge <= 6", splitter.Frame.Size.Height)
	}
	beforeDrag := app.Find("id:commit-details").Frame.Size.Height
	app.Pan("id:commit-details-splitter", core.Point{Y: 60})
	afterDrag := app.Find("id:commit-details").Frame.Size.Height
	if afterDrag >= beforeDrag {
		t.Fatalf("panning splitter down did not shrink details: before=%v after=%v", beforeDrag, afterDrag)
	}
	if saved.DetailsHeight != float32(afterDrag) {
		t.Fatalf("persisted DetailsHeight = %v, want %v", saved.DetailsHeight, afterDrag)
	}
	app.DoublePress("id:commit-details-splitter")
	if saved.DetailsHeight != 0 {
		t.Fatalf("double-press splitter DetailsHeight = %v, want 0", saved.DetailsHeight)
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

func TestCommitRowDefaultAndCompactModes(t *testing.T) {
	repo := tempDir(t)
	g := Git{}.withEnv("GIT_AUTHOR_NAME=Alice Example", "GIT_AUTHOR_EMAIL=alice@example.com", "GIT_COMMITTER_NAME=Alice Example", "GIT_COMMITTER_EMAIL=alice@example.com")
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
	run("commit", "-q", "-m", "commit with many long refs")
	// Add several long branch names at HEAD so their combined ref pills exceed 320pt.
	for _, br := range []string{
		"feature/very-long-branch-name-one",
		"feature/very-long-branch-name-two",
		"feature/very-long-branch-name-three",
	} {
		run("branch", br)
	}
	shortHash, err := g.Run(repo, "rev-parse", "--short", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	// Default mode preserves author name, short SHA and 320pt ref pill cap.
	var defView *View
	defApp := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		defView = New(Options{Dispatch: cx.Post, Host: envHost(g)})
		cx.Cleanup(defView.Close)
		return defView.Node()
	}, nsgotest.Size(1400, 700))
	defView.SetPath(repo)
	defApp.WaitUntil(5*time.Second, func() bool { return !defView.Loading() && len(defView.repo.commits) == 1 })
	defApp.WaitFor("id:history >> text:commit with many long refs", 2*time.Second)
	defApp.Find("id:history >> text:Alice Example")
	defApp.Find("id:history >> text:" + shortHash)
	defApp.Find("id:history >> role:image Alice Example")

	// Compact mode omits author name and short SHA, keeps avatar+tooltip and uncapped ref pills,
	// while full SHA stays available in commit details.
	var compactView *View
	compactApp := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		compactView = New(Options{Dispatch: cx.Post, Host: envHost(g), CompactCommitRows: true})
		cx.Cleanup(compactView.Close)
		return compactView.Node()
	}, nsgotest.Size(1400, 700))
	compactView.SetPath(repo)
	compactApp.WaitUntil(5*time.Second, func() bool { return !compactView.Loading() && len(compactView.repo.commits) == 1 })
	compactApp.WaitFor("id:history >> text:commit with many long refs", 2*time.Second)
	if compactApp.Exists("id:history >> text:Alice Example") {
		t.Fatal("compact commit row should not display author name column")
	}
	if compactApp.Exists("id:history >> text:" + shortHash) {
		t.Fatal("compact commit row should not display short SHA column")
	}
	compactApp.Find("id:history >> id:commit-row-author-tooltip")
	compactApp.Find("id:history >> role:image Alice Example")
	pills := []*nsgotest.View{
		compactApp.Find("id:history >> id:commit-ref-pill-branches/feature/very-long-branch-name-one"),
		compactApp.Find("id:history >> id:commit-ref-pill-branches/feature/very-long-branch-name-two"),
		compactApp.Find("id:history >> id:commit-ref-pill-branches/feature/very-long-branch-name-three"),
	}
	minX := pills[0].Frame.Origin.X
	maxRight := pills[0].Frame.Origin.X + pills[0].Frame.Size.Width
	for _, p := range pills[1:] {
		if p.Frame.Origin.X < minX {
			minX = p.Frame.Origin.X
		}
		if r := p.Frame.Origin.X + p.Frame.Size.Width; r > maxRight {
			maxRight = r
		}
	}
	pillsSpan := maxRight - minX
	if pillsSpan <= 320 {
		t.Fatalf("compact ref pills span = %v, want > 320 (uncapped)", pillsSpan)
	}
	// Full SHA remains in commit details.
	compactApp.Press("id:toggle-details")
	compactApp.WaitFor("id:commit-message-pane >> text:"+compactView.repo.commits[0].Hash, 2*time.Second)
}

// TestNarrowHistoryKeepsRefsReadable shows the history beside the refs in a
// view that is 400 wide, as in a side column: a row gives up its date before
// the labels, of which one stays readable and the others are counted.
func TestNarrowHistoryKeepsRefsReadable(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(tempDir(t))
	g := Git{}.withEnv("GIT_AUTHOR_NAME=Alice Example", "GIT_AUTHOR_EMAIL=alice@example.com", "GIT_COMMITTER_NAME=Alice Example", "GIT_COMMITTER_EMAIL=alice@example.com")
	run := func(args ...string) {
		t.Helper()
		if _, err := g.Run(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	run("commit", "-q", "--allow-empty", "-m", "feat: greet by name")
	run("branch", "feature/a-very-long-name-of-a-branch")
	run("commit", "-q", "--allow-empty", "-m", "docs: explain at length what the program does")
	run("tag", "v1")
	run("branch", "topic")
	run("bisect", "start")
	run("bisect", "bad")
	for _, compact := range []bool{true, false} {
		var v *View
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			v = New(Options{Dispatch: cx.Post, Host: envHost(g), CompactCommitRows: compact})
			cx.Cleanup(v.Close)
			return v.Node()
		}, nsgotest.Size(400, 700))
		v.SetPath(repo)
		app.WaitUntil(5*time.Second, func() bool { return !v.Loading() && len(v.repo.commits) == 2 && v.repo.bisect.Active })
		app.WaitFor("id:history >> id:bisect-pill-bad", 2*time.Second)
		list := app.Find("id:history").Frame
		right := list.Origin.X + list.Size.Width
		width := func(selector string) core.Points {
			t.Helper()
			f := app.Find(selector).Frame
			if f.Origin.X < list.Origin.X || f.Origin.X+f.Size.Width > right {
				t.Errorf("%s at %v reaches out of the list %v", selector, f, list)
			}
			return f.Size.Width
		}
		for selector, least := range map[string]core.Points{
			"id:history >> id:bisect-pill-bad":                                               30,
			"id:history >> id:commit-ref-pill-branches/main":                                 45,
			"id:history >> id:commit-more-refs":                                              10,
			"id:history >> id:commit-ref-pill-branches/feature/a-very-long-name-of-a-branch": 64,
			"id:history >> text:docs: explain at length what the program does":               40,
			"id:history >> text:feat: greet by name":                                         64,
		} {
			if w := width(selector); w < least {
				t.Errorf("compact %v: %s is %v wide, want at least %v", compact, selector, w, least)
			}
		}
		if n := len(app.Query("id:history >> id:commit-row-author-tooltip")); n != 2 {
			t.Errorf("compact %v: %d rows show their author, want 2", compact, n)
		}
		if app.Exists("id:history >> text:" + time.Now().Format("2006-01-02")) {
			t.Errorf("compact %v: a narrow row shows the date", compact)
		}
		if t.Failed() {
			t.Log(app.Dump())
		}
	}
}
