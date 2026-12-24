package gitview

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/diff"
)

func TestViewKeepsEditsMadeSinceTheDiff(t *testing.T) {
	repo := testRepo(t)
	file := filepath.Join(repo, "a.txt")
	os.WriteFile(file, []byte("1\n2\n3\n4\n5\n"), 0644)
	git(t, repo, "commit", "-q", "-am", "lines")
	os.WriteFile(file, []byte("one\n2\n3\n4\nfive\n"), 0644)
	v, app, wait := startView(t, Options{})
	v.SetPath(repo)
	p := v.current
	ready := func() bool {
		return v.syncingOp() == "" && !v.Loading() && p.loaded && !p.loading && !p.fileLoading && p.compared
	}
	wait(ready)

	// Another program rewrites a line the diff shows, which the view has not read yet.
	const edited = "one\n2\n3\n4\nFIVE\n"
	os.WriteFile(file, []byte(edited), 0644)
	first := diff.Region{Old: []int{0}, New: []int{0}}
	refused := func(title string) {
		t.Helper()
		wait(ready)
		if v.lastToast != (toastContent{title, v.text("file_changed_since")}) {
			t.Fatalf("toast %+v", v.lastToast)
		}
		if data, _ := os.ReadFile(file); string(data) != edited {
			t.Fatalf("file %q", data)
		}
		if out, _ := v.git.Run(repo, "diff", "--cached", "--name-only"); out != "" {
			t.Fatalf("staged %q", out)
		}
		v.lastToast = toastContent{}
	}
	v.discardRegion(p, first)
	app.WaitFor("id:discard-change-dialog", time.Second)
	app.Press("id:discard-change-dialog >> id:confirm")
	refused(v.text("discard_failed"))

	// The failure reread the file, so change it once more.
	const again = "one\n2\n3\n4\nfive\n"
	os.WriteFile(file, []byte(again), 0644)
	v.Reload()
	wait(ready)
	wait(func() bool { return string(p.after) == again })
	os.WriteFile(file, []byte(edited), 0644)
	v.stageRegion(p, first)
	refused(v.text("stage_failed"))

	// What the diff shows can be staged once it is current.
	wait(func() bool { return ready() && string(p.after) == edited })
	v.stageRegion(p, first)
	wait(ready)
	if out, _ := v.git.Run(repo, "show", ":a.txt"); out != "one\n2\n3\n4\n5" {
		t.Fatalf("staged %q, toast %+v", out, v.lastToast)
	}
}

func TestViewKeepsConflictEditsMadeSinceTheResolver(t *testing.T) {
	repo := testRepo(t)
	file := filepath.Join(repo, "a.txt")
	git(t, repo, "switch", "-q", "-c", "topic")
	os.WriteFile(file, []byte("topic\n"), 0644)
	git(t, repo, "commit", "-q", "-am", "topic")
	git(t, repo, "switch", "-q", "main")
	os.WriteFile(file, []byte("main\n"), 0644)
	git(t, repo, "commit", "-q", "-am", "main")
	if err := (Git{}).Merge(repo, "refs/heads/topic", IntegrateOptions{}); err == nil {
		t.Fatal("merge did not conflict")
	}
	v, app, wait := startView(t, Options{})
	v.SetPath(repo)
	wait(func() bool { return !v.Loading() && v.current.loaded && !v.current.loading })
	v.openConflictResolver(repo, "a.txt")
	wait(func() bool { return v.conflictResolver.open && !v.conflictResolver.loading })
	app.WaitFor("id:conflict-ours-0", time.Second)
	app.Press("id:conflict-ours-0")
	os.WriteFile(file, []byte("merged by hand\n"), 0644)
	app.Press("id:conflict-resolver-dialog >> id:confirm")
	wait(func() bool { return v.syncingOp() == "" && !v.Loading() && v.lastToast.title != "" })
	if v.lastToast.description != v.text("file_changed_since") {
		t.Fatalf("toast %+v", v.lastToast)
	}
	if data, _ := os.ReadFile(file); string(data) != "merged by hand\n" {
		t.Fatalf("file %q", data)
	}
	if v.conflictCount() != 1 {
		t.Fatalf("%d conflicts", v.conflictCount())
	}
}

func TestViewFinishesWritesAfterClose(t *testing.T) {
	repo := testRepo(t)
	var wrote []string
	v, _, wait := startView(t, Options{OnWrite: func(op, _ string) { wrote = append(wrote, op) }})
	v.SetPath(repo)
	wait(func() bool { return !v.Loading() })
	if v.Writing() != 0 {
		t.Fatalf("writing %d", v.Writing())
	}
	release := make(chan struct{})
	v.syncRepository(opFetch, "Fetch failed", func(Git, string) error {
		<-release
		return errors.New("no route")
	})
	if v.Writing() != 1 {
		t.Fatalf("writing %d", v.Writing())
	}
	v.Close()
	close(release)
	wait(func() bool { return v.Writing() == 0 })
	if !slices.Equal(wrote, []string{opFetch}) || v.lastToast != (toastContent{"Fetch failed", "no route"}) {
		t.Fatalf("wrote %v, toast %+v", wrote, v.lastToast)
	}
}
