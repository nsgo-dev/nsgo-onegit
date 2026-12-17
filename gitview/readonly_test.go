package gitview

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// flattenMenuLabels collects every non-separator label across items and nested
// submenus so tests can assert forbidden actions are absent at every level.
func flattenMenuLabels(items []core.MenuItem) []string {
	var out []string
	for _, it := range items {
		if it.Separator {
			continue
		}
		out = append(out, it.Label)
		if len(it.Items) > 0 {
			out = append(out, flattenMenuLabels(it.Items)...)
		}
	}
	return out
}

func assertNoEmptySubmenus(t *testing.T, name string, items []core.MenuItem) {
	t.Helper()
	for _, it := range items {
		if it.Items != nil && len(it.Items) == 0 {
			t.Fatalf("%s has empty submenu %q", name, it.Label)
		}
		if len(it.Items) > 0 {
			assertNoEmptySubmenus(t, name+"/"+it.Label, it.Items)
		}
	}
}

func assertNoneContain(t *testing.T, name string, labels []string, forbidden ...string) {
	t.Helper()
	for _, label := range labels {
		low := strings.ToLower(label)
		for _, bad := range forbidden {
			if strings.Contains(low, strings.ToLower(bad)) {
				t.Fatalf("%s contains forbidden item %q (matched %q); all labels: %v", name, label, bad, labels)
			}
		}
	}
}

func assertContains(t *testing.T, name string, labels []string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !slices.ContainsFunc(labels, func(l string) bool { return strings.Contains(l, w) }) {
			t.Fatalf("%s missing expected item %q; all labels: %v", name, w, labels)
		}
	}
}

func TestReadOnlyModeHidesMutationsAndKeepsReadOnlyActions(t *testing.T) {
	base := tempDir(t)
	upstream := filepath.Join(base, "upstream.git")
	repo := filepath.Join(base, "work")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	g := Git{}.withEnv("GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	runIn := func(dir string, args ...string) {
		t.Helper()
		if _, err := g.Run(dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	runIn(base, "init", "-q", "--bare", upstream)
	runIn(repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIn(repo, "add", ".")
	runIn(repo, "commit", "-q", "-m", "first commit")
	runIn(repo, "tag", "v1.0")
	runIn(repo, "checkout", "-q", "-b", "feature/topic")
	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIn(repo, "add", ".")
	runIn(repo, "commit", "-q", "-m", "topic commit")
	runIn(repo, "checkout", "-q", "main")
	runIn(repo, "remote", "add", "origin", upstream)
	runIn(repo, "push", "-q", "-u", "origin", "main")
	// Create a stash so stash rows and menus are populated.
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("stashed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIn(repo, "stash", "push", "-q", "-m", "wip stash")

	var v *View
	var hostNewBranch, hostNewTag int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.OnKey("mod+shift+b", func() { hostNewBranch++ })
		cx.OnKey("mod+shift+g", func() { hostNewTag++ })
		v = New(Options{
			Dispatch:         cx.Post,
			Language:         "en",
			Host:             envHost(g),
			HideToolbarStash: true,
			ReadOnly:         true,
		})
		v.Bind(cx)
		cx.Cleanup(v.Close)
		return core.View{
			Style: ui.FillRest,
			Children: []core.Node{
				row(8, v.ToolbarCompact(cx, nil), v.ToolbarUtilities(cx)),
				v.Node(),
			},
		}
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))

	v.SetPath(repo)
	app.WaitUntil(10*time.Second, func() bool {
		return !v.Loading() && v.repo.loaded && len(v.repo.commits) >= 2 && len(v.repo.stashes) == 1
	})

	// 1. Sync toolbar (Fetch/Pull/Push) still works in ReadOnly mode.
	if app.Find("id:toolbar-fetch").Props.Disabled {
		t.Fatal("toolbar-fetch should stay enabled in ReadOnly mode")
	}
	if app.Find("id:toolbar-pull").Props.Disabled {
		t.Fatal("toolbar-pull should stay enabled in ReadOnly mode")
	}
	if app.Find("id:toolbar-push").Props.Disabled {
		t.Fatal("toolbar-push should stay enabled in ReadOnly mode")
	}

	// 2. mod+shift+b and mod+shift+g are not registered by gitview and propagate to host.
	app.Key("mod+shift+b")
	app.Key("mod+shift+g")
	if hostNewBranch != 1 || hostNewTag != 1 {
		t.Fatalf("shortcuts not propagated to host: mod+shift+b=%d mod+shift+g=%d", hostNewBranch, hostNewTag)
	}
	if v.action.open {
		t.Fatal("mod+shift+b/g should not open ref action dialog in ReadOnly mode")
	}

	// 3. Double-click / activate on commits, branches, tags and stashes must not checkout or apply.
	topicCommit := v.repo.commits[0]
	v.activateCommit(topicCommit)
	app.Settle()
	if v.action.open {
		t.Fatal("activateCommit should not open checkout dialog in ReadOnly mode")
	}
	if branch := v.checkedOutBranch(); branch != "main" {
		t.Fatalf("checked out branch changed to %q after activateCommit", branch)
	}
	topicNode := findRefNode(v.repo.refTrees.branches, "feature/topic")
	if topicNode == nil {
		t.Fatal("missing feature/topic branch node")
	}
	v.openCheckout(nodeTarget("branches", topicNode))
	app.Settle()
	if v.action.open || v.checkedOutBranch() != "main" {
		t.Fatal("openCheckout on branch must be a no-op in ReadOnly mode")
	}
	tagNode := findRefNode(v.repo.refTrees.tags, "v1.0")
	if tagNode == nil {
		t.Fatal("missing v1.0 tag node")
	}
	v.openCheckout(nodeTarget("tags", tagNode))
	app.Settle()
	if v.action.open {
		t.Fatal("openCheckout on tag must be a no-op in ReadOnly mode")
	}
	app.DoublePress("id:stash-" + v.repo.stashes[0].Hash)
	if v.applyStash.open {
		t.Fatal("double-clicking stash must not open apply dialog in ReadOnly mode")
	}

	// 4. Single & multi-commit menus.
	commitItems := v.commitMenu(v.cx, topicCommit)
	assertNoEmptySubmenus(t, "commitMenu", commitItems)
	commitLabels := flattenMenuLabels(commitItems)
	assertNoneContain(t, "commitMenu", commitLabels,
		"New Branch", "New Tag", "Interactive Rebase", "Reword", "Edit", "Squash", "Fixup", "Drop",
		"Merge", "Rebase", "Reset", "Checkout", "Worktree", "Cherry-pick", "Revert", "Bisect",
		"Delete", "Rename", "Pull", "Push", "Fast-Forward", "Track")
	assertContains(t, "commitMenu", commitLabels, "Save as Patch", "Compare to Local Changes", "Copy Commit SHA", "Copy Commit Info")

	multiItems := v.multiCommitMenu(v.cx, v.repo.commits[:2])
	assertNoEmptySubmenus(t, "multiCommitMenu", multiItems)
	multiLabels := flattenMenuLabels(multiItems)
	assertNoneContain(t, "multiCommitMenu", multiLabels, "Cherry-pick", "Revert", "Squash")
	assertContains(t, "multiCommitMenu", multiLabels, "Compare", "Save", "Copy")

	// 5. Ref menus (local branch, remote branch, tag, ref folder, remote).
	branchItems := v.refMenu(v.cx, nodeTarget("branches", topicNode), topicNode)
	assertNoEmptySubmenus(t, "branchMenu", branchItems)
	branchLabels := flattenMenuLabels(branchItems)
	assertNoneContain(t, "branchMenu", branchLabels,
		"Checkout", "Worktree", "Fast-Forward", "Pull", "Push", "Merge", "Rebase",
		"New Branch", "New Tag", "Track", "Upstream", "Rename", "Delete")
	assertContains(t, "branchMenu", branchLabels, "Pin", "Filter Commits", "Copy Branch Name")

	remoteNode := findRefNode(v.repo.refTrees.remotes, "origin/main")
	if remoteNode == nil {
		t.Fatal("missing origin/main remote node")
	}
	remoteBranchItems := v.refMenu(v.cx, nodeTarget("remotes", remoteNode), remoteNode)
	assertNoEmptySubmenus(t, "remoteBranchMenu", remoteBranchItems)
	remoteBranchLabels := flattenMenuLabels(remoteBranchItems)
	assertNoneContain(t, "remoteBranchMenu", remoteBranchLabels,
		"Checkout", "Worktree", "Pull", "Merge", "Rebase", "New Branch", "New Tag", "Fetch", "Delete")
	assertContains(t, "remoteBranchMenu", remoteBranchLabels, "Pin", "Filter Commits", "Copy")

	tagItems := v.refMenu(v.cx, nodeTarget("tags", tagNode), tagNode)
	assertNoEmptySubmenus(t, "tagMenu", tagItems)
	tagLabels := flattenMenuLabels(tagItems)
	assertNoneContain(t, "tagMenu", tagLabels, "Checkout", "Push", "Delete")
	assertContains(t, "tagMenu", tagLabels, "Pin", "Filter Commits", "Copy Tag Name")

	folderNode := v.repo.refTrees.branches[0]
	for _, fn := range v.repo.refTrees.branches {
		if fn.children != nil {
			folderNode = fn
			break
		}
	}
	folderLabels := flattenMenuLabels(v.refFolderMenu(v.cx, "branches", folderNode))
	assertNoneContain(t, "refFolderMenu", folderLabels, "Delete")
	assertContains(t, "refFolderMenu", folderLabels, "Expand", "Collapse", "Copy")

	remoteLabels := flattenMenuLabels(v.remoteMenu(v.cx, "origin"))
	assertNoneContain(t, "remoteMenu", remoteLabels, "Fetch", "Prune", "Edit", "Delete", "Add Remote", "Auto")
	assertContains(t, "remoteMenu", remoteLabels, "Copy")

	// 6. Group header menus & Repository Actions menu.
	assertNoneContain(t, "branchGroupMenu", flattenMenuLabels(v.branchGroupMenu()),
		"New Branch", "Stale", "Push", "Delete", "Worktree", "Git Flow")
	assertNoneContain(t, "remoteGroupMenu", flattenMenuLabels(v.remoteGroupMenu()), "Fetch", "Add Remote")
	assertNoneContain(t, "tagGroupMenu", flattenMenuLabels(v.tagGroupMenu()), "New Tag", "Fetch", "Push", "Delete")
	assertNoneContain(t, "stashGroupMenu", flattenMenuLabels(v.stashGroupMenu()), "Save Stash", "Apply", "Pop", "Clear")
	assertContains(t, "stashGroupMenu", flattenMenuLabels(v.stashGroupMenu()), "Hide Stashes")
	if items := v.submoduleGroupMenu(); len(items) != 0 {
		t.Fatalf("submoduleGroupMenu in ReadOnly mode = %v, want empty (no popup)", flattenMenuLabels(items))
	}
	assertNoneContain(t, "repoActionsMenu", flattenMenuLabels(v.repoActionsMenu()), "Git Flow", "Bisect", "Settings")
	assertContains(t, "repoActionsMenu", flattenMenuLabels(v.repoActionsMenu()), "Activity Log", "Statistics")

	// All commits menu via right-click.
	app.RightClick("id:all-commits")
	allCommitsLabels := menuLabels(app)
	assertNoneContain(t, "all-commits menu", allCommitsLabels, "Fetch", "Apply Patch", "Add Submodule", "Settings")
	assertContains(t, "all-commits menu", allCommitsLabels, "Search", "Refresh")

	// 7. File context menus (commit changes, stash files, LFS enabled).
	v.repo.usesLFS = true
	v.history.selected = topicCommit.Hash
	v.history.changes.changes = Changes{Files: []FileChange{{Path: "b.txt", Status: 'A'}}}
	v.history.changes.tree = newChangeTree(v.history.changes.changes.Files)
	commitFileLabels := flattenMenuLabels(v.allFilesMenu(v.cx, v.history.changes, AreaAll, "b.txt"))
	assertNoneContain(t, "commit allFilesMenu", commitFileLabels, "Reset File", "Restore", "Lock", "Unlock")
	assertContains(t, "commit allFilesMenu", commitFileLabels, "File History", "Blame", "Copy")

	v.stash = v.repo.stashes[0].Hash
	v.stashFiles.changes = Changes{Files: []FileChange{{Path: "a.txt", Status: 'M'}}}
	v.stashFiles.tree = newChangeTree(v.stashFiles.changes.Files)
	stashFileLabels := flattenMenuLabels(v.allFilesMenu(v.cx, v.stashFiles, AreaAll, "a.txt"))
	assertNoneContain(t, "stash allFilesMenu", stashFileLabels, "Apply", "Lock", "Unlock")
	assertContains(t, "stash allFilesMenu", stashFileLabels, "File History", "Copy")

	// 8. Default mode (ReadOnly: false) still exposes mutating actions unchanged.
	var defView *View
	defApp := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		defView = New(Options{Dispatch: cx.Post, Language: "en", Host: envHost(g)})
		defView.Bind(cx)
		cx.Cleanup(defView.Close)
		return defView.Node()
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	defView.SetPath(repo)
	defApp.WaitUntil(10*time.Second, func() bool { return !defView.Loading() && defView.repo.loaded && len(defView.repo.commits) >= 2 })

	defCommitLabels := flattenMenuLabels(defView.commitMenu(defView.cx, defView.repo.commits[0]))
	assertContains(t, "default commitMenu", defCommitLabels, "New Branch", "New Tag", "Checkout Commit", "Cherry-pick")
	defBranchNode := findRefNode(defView.repo.refTrees.branches, "feature/topic")
	defBranchLabels := flattenMenuLabels(defView.refMenu(defView.cx, nodeTarget("branches", defBranchNode), defBranchNode))
	assertContains(t, "default branchMenu", defBranchLabels, "Checkout", "Delete")
	if len(defView.submoduleGroupMenu()) == 0 {
		t.Fatal("default submoduleGroupMenu should not be empty")
	}
}
