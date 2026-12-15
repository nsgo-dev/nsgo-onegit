package gitview

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-onegit/gitview/host"
)

// fakeHost is a Windows machine holding a repository at V:\work\repo and
// temporary files under V:\tmp. It maps them to local directories and runs
// the local git, translating paths both ways, so the view never sees a local
// path, and fails the test when one reaches it.
type fakeHost struct {
	t     *testing.T
	roots [][2]string // virtual root, local directory
	local *host.Local

	mu       sync.Mutex
	commands [][]string
	temps    []string
	removed  []string
	written  []string
}

func newFakeHost(t *testing.T, repo string) *fakeHost {
	tmp, err := filepath.EvalSymlinks(tempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return &fakeHost{t: t,
		roots: [][2]string{{`V:\work\repo`, repo}, {`V:\tmp`, tmp}},
		local: &host.Local{Env: append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")},
	}
}

func (h *fakeHost) OS() string { return "windows" }

// localPath maps a virtual path, with either separator, to the local one.
func (h *fakeHost) localPath(p string) string {
	h.t.Helper()
	for _, r := range h.roots {
		for _, root := range []string{r[0], strings.ReplaceAll(r[0], `\`, "/")} {
			if rest, ok := strings.CutPrefix(p, root); ok && (rest == "" || rest[0] == '\\' || rest[0] == '/') {
				return r[1] + strings.ReplaceAll(rest, `\`, "/")
			}
		}
	}
	h.t.Errorf("host got a path outside its roots: %q", p)
	return filepath.Join(h.t.TempDir(), "outside")
}

// localText maps virtual paths inside text, such as an argument, an
// environment entry or a script, to local ones. Git on Windows writes paths
// with slashes, as the view does in scripts.
func (h *fakeHost) localText(s string) string {
	h.t.Helper()
	for _, r := range h.roots {
		if strings.HasPrefix(s, r[0]) {
			return h.localPath(s)
		}
		s = strings.ReplaceAll(s, strings.ReplaceAll(r[0], `\`, "/"), r[1])
		if strings.Contains(s, r[1]+`\`) {
			h.t.Errorf("host got a mixed path in %q", s)
		}
	}
	return s
}

// virtualText maps local paths in git's output to virtual ones, as Git for
// Windows writes them.
func (h *fakeHost) virtualText(s string) string {
	for _, r := range h.roots {
		s = strings.ReplaceAll(s, r[1], strings.ReplaceAll(r[0], `\`, "/"))
	}
	return s
}

func (h *fakeHost) noLocal(values ...string) {
	h.t.Helper()
	for _, v := range values {
		for _, r := range h.roots {
			if strings.Contains(v, r[1]) {
				h.t.Errorf("view used a local path: %q", v)
			}
		}
	}
}

func (h *fakeHost) Run(ctx context.Context, c host.Command) (int, error) {
	h.noLocal(append(append([]string{c.Dir}, c.Args...), c.Env...)...)
	if c.Name != "git" {
		h.t.Errorf("ran %q", c.Name)
	}
	h.mu.Lock()
	h.commands = append(h.commands, c.Args)
	h.mu.Unlock()
	local := host.Command{Name: c.Name, Stdin: c.Stdin}
	if c.Dir != "" {
		local.Dir = h.localPath(c.Dir)
	}
	for _, a := range c.Args {
		local.Args = append(local.Args, h.localText(a))
	}
	for _, e := range c.Env {
		local.Env = append(local.Env, h.localText(e))
	}
	var stdout, stderr bytes.Buffer
	local.Stdout, local.Stderr = &stdout, &stderr
	code, err := h.local.Run(ctx, local)
	if c.Stdout != nil {
		c.Stdout.Write([]byte(h.virtualText(stdout.String())))
	}
	if c.Stderr != nil {
		c.Stderr.Write([]byte(h.virtualText(stderr.String())))
	}
	return code, err
}

func (h *fakeHost) LookPath(_ context.Context, name string) (string, error) {
	if name == "git" {
		return `C:\Program Files\Git\cmd\git.exe`, nil
	}
	return "", fmt.Errorf("%s: %w", name, fs.ErrNotExist)
}

func (h *fakeHost) ReadFile(_ context.Context, p string) ([]byte, error) {
	h.noLocal(p)
	return os.ReadFile(h.localPath(p))
}

func (h *fakeHost) WriteFile(_ context.Context, p string, data []byte, perm fs.FileMode) error {
	h.noLocal(p, string(data))
	h.mu.Lock()
	h.written = append(h.written, p)
	h.mu.Unlock()
	if strings.HasPrefix(p, `V:\tmp\`) {
		// Scripts name the host's paths, which local programs read here.
		data = []byte(h.localText(string(data)))
	}
	return os.WriteFile(h.localPath(p), data, perm)
}

func (h *fakeHost) Stat(_ context.Context, p string) (host.FileInfo, error) {
	h.noLocal(p)
	info, err := os.Stat(h.localPath(p))
	if err != nil {
		return host.FileInfo{}, err
	}
	return host.FileInfo{Mode: info.Mode(), Size: info.Size()}, nil
}

func (h *fakeHost) Lstat(_ context.Context, p string) (host.FileInfo, error) {
	h.noLocal(p)
	info, err := os.Lstat(h.localPath(p))
	if err != nil {
		return host.FileInfo{}, err
	}
	return host.FileInfo{Mode: info.Mode(), Size: info.Size()}, nil
}

func (h *fakeHost) Readlink(_ context.Context, p string) (string, error) {
	h.noLocal(p)
	return os.Readlink(h.localPath(p))
}

func (h *fakeHost) MkdirAll(_ context.Context, p string, perm fs.FileMode) error {
	h.noLocal(p)
	return os.MkdirAll(h.localPath(p), perm)
}

func (h *fakeHost) MkdirTemp(_ context.Context, pattern string) (string, error) {
	dir, err := os.MkdirTemp(h.roots[1][1], pattern)
	if err != nil {
		return "", err
	}
	p := `V:\tmp\` + filepath.Base(dir)
	h.mu.Lock()
	h.temps = append(h.temps, p)
	h.mu.Unlock()
	return p, nil
}

func (h *fakeHost) RemoveAll(_ context.Context, p string) error {
	h.noLocal(p)
	h.mu.Lock()
	h.removed = append(h.removed, p)
	h.mu.Unlock()
	return os.RemoveAll(h.localPath(p))
}

// TestViewRunsOnFakeHost drives the view against a repository it reaches
// only through a Windows host, by its virtual path: its history, changes,
// staging, a commit, an interactive rebase and a conflict resolution.
func TestViewRunsOnFakeHost(t *testing.T) {
	repo := testRepo(t)
	os.WriteFile(filepath.Join(repo, "b.txt"), []byte("2\n"), 0o644)
	git(t, repo, "add", "b.txt")
	git(t, repo, "commit", "-q", "-m", "second")
	os.WriteFile(filepath.Join(repo, "b.txt"), []byte("3\n"), 0o644)
	git(t, repo, "commit", "-q", "-am", "third")
	h := newFakeHost(t, repo)
	const path = `V:\work\repo`

	v, app, wait := startView(t, Options{Language: "en", Host: h})
	v.SetPath(path)

	// History, read by the virtual path.
	wait(func() bool { return !v.Loading() && len(v.repo.commits) == 3 && v.tracking.Branch == "main" })
	if len(v.repo.checkouts) != 1 || v.repo.checkouts[0].Path != path {
		t.Fatalf("worktrees %+v", v.repo.checkouts)
	}
	app.WaitFor(commitRow("third"), time.Second)

	// An interactive rebase rewords "second" and drops "third" with editor
	// scripts in the host's temporary directory, which it then removes.
	app.RightClick(commitRow("second"))
	app.ChoosePopup("Interactive Rebase", "Interactively Rebase 'main' to Here…")
	wait(func() bool { return !v.interactive.loading })
	app.WaitFor("id:interactive-rebase-dialog", time.Second)
	app.Press("id:rebase-action-0")
	app.ChoosePopup("Reword")
	app.WaitFor("id:reword-message", time.Second)
	app.Clear("id:reword-message")
	app.Type("id:reword-message", "second reworded")
	app.Press("id:rebase-row-1")
	app.Press("id:rebase-quick-drop")
	app.Press("id:interactive-rebase-dialog >> id:confirm")
	wait(func() bool {
		log, _ := v.git.Run(path, "log", "--format=%s")
		return v.syncingOp() == "" && !v.Loading() && log == "second reworded\ninit"
	})
	h.mu.Lock()
	temps, removed := slices.Clone(h.temps), slices.Clone(h.removed)
	h.mu.Unlock()
	if len(temps) != 1 || !slices.Equal(removed, temps) {
		t.Fatalf("temporary directories %q, removed %q", temps, removed)
	}

	// Changes read the worktree's files through the host; staging a file and
	// committing it leaves the untracked one.
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("1\n2\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "new.txt"), []byte("n\nn\n"), 0o644)
	v.Reload()
	p := v.current
	shown := func() bool { return p.loaded && !p.loading && !p.fileLoading && v.syncingOp() == "" && !v.Loading() }
	wait(func() bool { return shown() && len(p.changes.Files) == 2 })
	app.Key("mod+1")
	if i := slices.IndexFunc(p.changes.Files, func(f FileChange) bool { return f.Path == "new.txt" }); i < 0 || p.changes.Files[i].Added != 2 {
		t.Fatalf("changes %+v", p.changes.Files)
	}
	v.selectFile(p, areaKeys[AreaUnstaged]+"a.txt")
	wait(func() bool { return shown() && p.file.Path == "a.txt" && p.compared && string(p.after) == "1\n2\n" })
	app.Press(fileRow(AreaUnstaged, "a.txt"))
	app.Press(fileRow(AreaUnstaged, "a.txt"))
	wait(func() bool { return shown() && len(areaFiles(p, AreaStaged)) == 1 })
	app.Type("id:commit-message", "edit a")
	app.Press("id:commit")
	wait(func() bool { return shown() && len(p.changes.Files) == 1 })
	if subject, _ := v.git.Run(path, "log", "-1", "--format=%s"); subject != "edit a" {
		t.Fatalf("commit %q", subject)
	}

	// A conflicting merge resolves in the 3-way resolver, which writes the
	// file on the host, and continues.
	git(t, repo, "switch", "-q", "-c", "topic", "HEAD~1")
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("1\ntopic\n"), 0o644)
	git(t, repo, "commit", "-q", "-am", "topic")
	git(t, repo, "switch", "-q", "main")
	if err := v.git.Merge(path, "topic", IntegrateOptions{}); err == nil {
		t.Fatal("merge did not conflict")
	}
	v.Reload()
	wait(func() bool { return shown() && v.repo.operation.Kind == OperationMerge && v.conflictCount() == 1 })
	app.WaitFor("text:Merge in progress", time.Second)
	v.selectFile(p, areaKeys[AreaUnstaged]+"a.txt")
	wait(func() bool { return shown() && p.text != nil && p.file.Status == 'U' })
	app.Press("id:resolve-conflicts-btn")
	wait(func() bool { return v.conflictResolver.open && !v.conflictResolver.loading })
	app.Press("id:conflict-both-0")
	app.Press("id:conflict-resolver-dialog >> id:confirm")
	wait(func() bool { return !v.conflictResolver.open && shown() && v.conflictCount() == 0 })
	if data, _ := os.ReadFile(filepath.Join(repo, "a.txt")); string(data) != "1\n2\ntopic\n" {
		t.Fatalf("resolved %q", data)
	}
	app.Press("id:operation-continue")
	wait(func() bool { return shown() && v.repo.operation.Kind == OperationNone })
	if subject, _ := v.git.Run(path, "log", "-1", "--format=%s"); !strings.HasPrefix(subject, "Merge") {
		t.Fatalf("merge commit %q", subject)
	}
	h.mu.Lock()
	written := slices.Clone(h.written)
	h.mu.Unlock()
	if !slices.Contains(written, `V:\work\repo\a.txt`) {
		t.Fatalf("host writes %q", written)
	}
}
