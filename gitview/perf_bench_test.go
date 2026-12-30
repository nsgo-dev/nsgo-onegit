package gitview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/nsgo-dev/nsgo/base/diff"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo-onegit/gitview/host"
)

func benchHash(i int) string {
	return fmt.Sprintf("%040x", i+1)
}

func makeBenchLogOutput(n int) string {
	var b strings.Builder
	b.Grow(n * 280)
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.FixedZone("", 8*3600))
	authors := []struct{ name, email string }{
		{"Alice Dev", "alice@example.com"},
		{"Bob Builder", "bob@example.com"},
		{"Carol Engineer", "carol@example.com"},
		{"David Maintainer", "david@example.com"},
		{"Eve Reviewer", "eve@example.com"},
	}
	for i := 0; i < n; i++ {
		h := benchHash(i)
		short := h[:8]
		var parents string
		switch {
		case i == n-1:
			parents = ""
		case i%11 == 0 && i+3 < n:
			parents = benchHash(i+1) + " " + benchHash(i+3)
		default:
			parents = benchHash(i + 1)
		}
		var refs string
		switch {
		case i == 0:
			refs = "HEAD -> main, origin/main"
		case i%50 == 0:
			refs = fmt.Sprintf("tag: v0.%d.0, origin/release/0.%d", i/50, i/50)
		case i%23 == 0:
			refs = fmt.Sprintf("feature/topic-%d", i)
		}
		a := authors[i%len(authors)]
		ts := baseTime.Add(-time.Duration(i) * 17 * time.Minute).Format(time.RFC3339)
		var coAuthors string
		if i%10 == 0 {
			co := authors[(i+1)%len(authors)]
			coAuthors = co.name + " <" + co.email + ">"
		}
		subject := fmt.Sprintf("feat(pkg%d): update component %d and refactor handler", i%25, i)
		var body string
		if i%3 == 0 {
			body = fmt.Sprintf("Detailed description for commit %d.\n\nResolves #%d and improves throughput.", i, 1000+i)
		}
		b.WriteString(h)
		b.WriteByte('\x1f')
		b.WriteString(short)
		b.WriteByte('\x1f')
		b.WriteString(parents)
		b.WriteByte('\x1f')
		b.WriteString(refs)
		b.WriteByte('\x1f')
		b.WriteString(a.name)
		b.WriteByte('\x1f')
		b.WriteString(a.email)
		b.WriteByte('\x1f')
		b.WriteString(ts)
		b.WriteByte('\x1f')
		b.WriteString(a.name)
		b.WriteByte('\x1f')
		b.WriteString(a.email)
		b.WriteByte('\x1f')
		b.WriteString(ts)
		b.WriteByte('\x1f')
		b.WriteString(coAuthors)
		b.WriteByte('\x1f')
		b.WriteString(subject)
		b.WriteByte('\x1f')
		b.WriteString(body)
		b.WriteByte('\x00')
	}
	return b.String()
}

func makeBenchRefsOutput(n int) string {
	var b strings.Builder
	b.Grow(n * 120)
	baseUnix := int64(1780000000)
	for i := 0; i < n; i++ {
		h := benchHash(i)
		ts := strconv.FormatInt(baseUnix-int64(i)*3600, 10)
		switch i % 3 {
		case 0:
			name := fmt.Sprintf("refs/heads/feature/team%d/branch-%03d", i%8, i)
			if i == 0 {
				name = "refs/heads/main"
			}
			track := ""
			if i%5 == 0 {
				track = "[ahead 2, behind 1]"
			}
			b.WriteString(name + "\x00" + h + "\x00\x00origin\x00" + name + "\x00" + track + "\x00" + ts + "\n")
		case 1:
			remote := "origin"
			if i%9 == 1 {
				remote = "upstream"
			}
			name := fmt.Sprintf("refs/remotes/%s/release/v%d/branch-%03d", remote, i%5, i)
			b.WriteString(name + "\x00" + h + "\x00\x00\x00\x00\x00" + ts + "\n")
		default:
			name := fmt.Sprintf("refs/tags/v%d.%d.%d", i/100, (i/10)%10, i%10)
			b.WriteString(name + "\x00" + benchHash(i+5000) + "\x00" + h + "\x00\x00\x00\x00" + ts + "\n")
		}
	}
	return b.String()
}

func makeBenchDiffOutputs(n int) (nameStatus, numstat []byte) {
	var ns, st bytes.Buffer
	for i := 0; i < n; i++ {
		dir := fmt.Sprintf("pkg/service%02d/internal/sub%d", i%20, i%5)
		file := fmt.Sprintf("%s/handler_%03d.go", dir, i)
		switch i % 10 {
		case 0:
			oldFile := fmt.Sprintf("%s/old_handler_%03d.go", dir, i)
			ns.WriteString("R100\x00" + oldFile + "\x00" + file + "\x00")
			st.WriteString("12\t8\t\x00" + oldFile + "\x00" + file + "\x00")
		case 1:
			ns.WriteString("A\x00" + file + "\x00")
			st.WriteString("45\t0\t" + file + "\x00")
		case 2:
			ns.WriteString("D\x00" + file + "\x00")
			st.WriteString("0\t30\t" + file + "\x00")
		default:
			ns.WriteString("M\x00" + file + "\x00")
			fmt.Fprintf(&st, "%d\t%d\t%s\x00", 5+i%40, 2+i%20, file)
		}
	}
	return ns.Bytes(), st.Bytes()
}

func makeBenchBlameOutput(n int) []byte {
	var b bytes.Buffer
	b.Grow(n * 320)
	baseUnix := int64(1780000000)
	for i := 0; i < n; i++ {
		commitIdx := i % 40
		h := benchHash(commitIdx)
		fmt.Fprintf(&b, "%s %d %d 1\n", h, i+1, i+1)
		fmt.Fprintf(&b, "author Author %d\n", commitIdx%7)
		fmt.Fprintf(&b, "author-mail <author%d@example.com>\n", commitIdx%7)
		fmt.Fprintf(&b, "author-time %d\n", baseUnix-int64(commitIdx)*7200)
		b.WriteString("author-tz +0800\n")
		fmt.Fprintf(&b, "committer Author %d\n", commitIdx%7)
		fmt.Fprintf(&b, "committer-mail <author%d@example.com>\n", commitIdx%7)
		fmt.Fprintf(&b, "committer-time %d\n", baseUnix-int64(commitIdx)*7200)
		b.WriteString("committer-tz +0800\n")
		fmt.Fprintf(&b, "summary commit summary %d\n", commitIdx)
		b.WriteString("filename pkg/service/handler.go\n")
		fmt.Fprintf(&b, "\tfunc line%d(x int) int { return x + %d }\n", i, i)
	}
	return b.Bytes()
}

func makeBenchFiles(n int) []FileChange {
	files := make([]FileChange, n)
	for i := 0; i < n; i++ {
		area := AreaUnstaged
		if i%3 == 0 {
			area = AreaStaged
		}
		p := fmt.Sprintf("apps/service%02d/internal/module%02d/sub/file_%03d.go", i%15, i%6, i)
		files[i] = FileChange{
			Path:    p,
			OldPath: p,
			Status:  'M',
			Added:   10 + i%30,
			Deleted: 3 + i%15,
			Area:    area,
		}
	}
	return files
}

func makeBenchTextPair(lines int) (before, after []byte) {
	var a, b bytes.Buffer
	for i := 0; i < lines; i++ {
		line := fmt.Sprintf("\tif value := compute(%d); value != expected%d { return fmt.Errorf(\"mismatch %%d\", value) }\n", i, i)
		a.WriteString(line)
		switch {
		case i%400 == 100:
			// Delete 3 lines, add 4 lines.
			b.WriteString(fmt.Sprintf("\t// updated block at %d\n", i))
			b.WriteString(fmt.Sprintf("\tif v := computeFast(%d); v != expected%d {\n", i, i))
			b.WriteString("\t\treturn errMismatch\n")
			b.WriteString("\t}\n")
		case i%400 == 101 || i%400 == 102:
			// Deleted in after.
		case i%50 == 0:
			// Whitespace-only difference.
			b.WriteString("  " + strings.ReplaceAll(line, " != ", "  !=  "))
		default:
			b.WriteString(line)
		}
	}
	return a.Bytes(), b.Bytes()
}

func makeBenchConflictText(lines, hunks int) string {
	var b strings.Builder
	stride := max(1, lines/max(1, hunks))
	for i := 0; i < lines; i++ {
		if i > 0 && i%stride == 0 {
			b.WriteString("<<<<<<< HEAD\n")
			fmt.Fprintf(&b, "\tval := oursFunc(%d)\n\tlog(val)\n", i)
			b.WriteString("||||||| base\n")
			fmt.Fprintf(&b, "\tval := baseFunc(%d)\n", i)
			b.WriteString("=======\n")
			fmt.Fprintf(&b, "\tval := theirsFunc(%d)\n\trecord(val)\n", i)
			b.WriteString(">>>>>>> feature/branch\n")
		} else {
			fmt.Fprintf(&b, "\tline %d: unchanged context in conflicted source file\n", i)
		}
	}
	return b.String()
}

type benchHost struct {
	head           string
	logOut         []byte
	refsOut        []byte
	diffNS         []byte
	diffStat       []byte
	diffCachedNS   []byte
	diffCachedStat []byte
	untrackedOut   []byte
	lsTreeOut      []byte
	blameOut       []byte
	worktrees      []byte
	remotesOut     []byte
	remoteNamesOut []byte
	stashesOut     []byte
	files          map[string][]byte
	blobs          map[string][]byte
}

func (h *benchHost) OS() string { return "darwin" }

func (h *benchHost) Run(_ context.Context, cmd host.Command) (int, error) {
	if cmd.Name != "git" {
		return 1, nil
	}
	args := cmd.Args
	if len(args) > 0 && args[0] == "--no-optional-locks" {
		args = args[1:]
	}
	if len(args) == 0 {
		return 1, nil
	}
	write := func(data []byte) (int, error) {
		if cmd.Stdout != nil && len(data) > 0 {
			_, _ = cmd.Stdout.Write(data)
		}
		return 0, nil
	}
	switch args[0] {
	case "rev-parse":
		if slices.Contains(args, "--show-toplevel") {
			return write([]byte("/repo\n"))
		}
		if slices.Contains(args, "--git-common-dir") || slices.Contains(args, "--git-dir") || slices.Contains(args, "--absolute-git-dir") {
			return write([]byte("/repo/.git\n"))
		}
		if slices.Contains(args, "--abbrev-ref") {
			return write([]byte("origin/main\n"))
		}
		return write([]byte(h.head + "\n"))
	case "symbolic-ref":
		return write([]byte("main\n"))
	case "rev-list":
		return write([]byte("0\t0\n"))
	case "for-each-ref":
		return write(h.refsOut)
	case "worktree":
		return write(h.worktrees)
	case "remote":
		if slices.Contains(args, "-v") {
			return write(h.remotesOut)
		}
		if len(h.remoteNamesOut) > 0 {
			return write(h.remoteNamesOut)
		}
		return write([]byte("origin\nupstream\nfork\n"))
	case "log":
		return write(h.logOut)
	case "blame":
		return write(h.blameOut)
	case "diff":
		cached := slices.Contains(args, "--cached")
		if slices.Contains(args, "--name-status") {
			if cached {
				return write(h.diffCachedNS)
			}
			return write(h.diffNS)
		}
		if slices.Contains(args, "--numstat") {
			if cached {
				return write(h.diffCachedStat)
			}
			return write(h.diffStat)
		}
		return 0, nil
	case "stash":
		if len(args) > 1 && args[1] == "list" && len(h.stashesOut) > 0 {
			return write(h.stashesOut)
		}
		return 0, nil
	case "ls-files":
		if len(h.untrackedOut) > 0 {
			return write(h.untrackedOut)
		}
		return 0, nil
	case "ls-tree":
		if len(h.lsTreeOut) > 0 {
			return write(h.lsTreeOut)
		}
		return 0, nil
	case "cat-file":
		if len(args) >= 3 && h.blobs != nil {
			if data, ok := h.blobs[args[2]]; ok {
				return write(data)
			}
		}
		return 1, nil
	case "submodule":
		return 0, nil
	default:
		return 1, nil
	}
}

func (h *benchHost) LookPath(context.Context, string) (string, error) { return "", fs.ErrNotExist }
func (h *benchHost) ReadFile(_ context.Context, path string) ([]byte, error) {
	if h.files != nil {
		if data, ok := h.files[path]; ok {
			return data, nil
		}
	}
	return nil, fs.ErrNotExist
}
func (h *benchHost) WriteFile(context.Context, string, []byte, fs.FileMode) error { return nil }
func (h *benchHost) Stat(_ context.Context, path string) (host.FileInfo, error) {
	if h.files != nil {
		if data, ok := h.files[path]; ok {
			return host.FileInfo{Mode: 0o644, Size: int64(len(data))}, nil
		}
	}
	return host.FileInfo{}, fs.ErrNotExist
}
func (h *benchHost) Lstat(_ context.Context, path string) (host.FileInfo, error) {
	if h.files != nil {
		if data, ok := h.files[path]; ok {
			return host.FileInfo{Mode: 0o644, Size: int64(len(data))}, nil
		}
	}
	return host.FileInfo{}, fs.ErrNotExist
}
func (h *benchHost) Readlink(context.Context, string) (string, error)    { return "", fs.ErrNotExist }
func (h *benchHost) MkdirAll(context.Context, string, fs.FileMode) error { return nil }
func (h *benchHost) MkdirTemp(context.Context, string) (string, error)   { return "", fs.ErrNotExist }
func (h *benchHost) RemoveAll(context.Context, string) error             { return nil }

func BenchmarkParseCommits_2000(b *testing.B) {
	raw := makeBenchLogOutput(2000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		commits := parseCommits(raw)
		if len(commits) != 2000 {
			b.Fatalf("len = %d", len(commits))
		}
	}
}

func BenchmarkGitRefs_500(b *testing.B) {
	h := &benchHost{refsOut: []byte(makeBenchRefsOutput(500))}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		refs, err := g.Refs("/repo")
		if err != nil || len(refs.Branches)+len(refs.Remotes)+len(refs.Tags) != 500 {
			b.Fatalf("refs err=%v", err)
		}
	}
}

func BenchmarkGitDiffFiles_500(b *testing.B) {
	ns, st := makeBenchDiffOutputs(500)
	h := &benchHost{diffNS: ns, diffStat: st}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		files, err := g.diffFiles("/repo", "diff", "HEAD")
		if err != nil || len(files) != 500 {
			b.Fatalf("files=%d err=%v", len(files), err)
		}
	}
}

func BenchmarkGitBlame_3000(b *testing.B) {
	h := &benchHost{blameOut: makeBenchBlameOutput(3000)}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		lines, err := g.Blame("/repo", "HEAD", "pkg/service/handler.go")
		if err != nil || len(lines) != 3000 {
			b.Fatalf("lines=%d err=%v", len(lines), err)
		}
	}
}

func BenchmarkSearchCommits_2000(b *testing.B) {
	commits := parseCommits(makeBenchLogOutput(2000))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		matches := searchCommits(commits, "refactor handler")
		if len(matches) == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkSearchCommitsNoMatch_2000(b *testing.B) {
	commits := parseCommits(makeBenchLogOutput(2000))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		matches := searchCommits(commits, "zzznomatchtoken999")
		if len(matches) != 0 {
			b.Fatalf("unexpected matches %d", len(matches))
		}
	}
}

func BenchmarkComputeHeadAncestors_2000(b *testing.B) {
	commits := parseCommits(makeBenchLogOutput(2000))
	head := commits[0].Hash
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := computeHeadAncestors(commits, head)
		if len(m) != 2000 {
			b.Fatalf("ancestors=%d", len(m))
		}
	}
}

func BenchmarkComputeHeadDescendants_2000(b *testing.B) {
	commits := parseCommits(makeBenchLogOutput(2000))
	head := commits[1000].Hash
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := computeHeadDescendants(commits, head)
		if len(m) == 0 {
			b.Fatal("expected descendants")
		}
	}
}

func BenchmarkChangeTree_500(b *testing.B) {
	files := makeBenchFiles(500)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t := newChangeTree(files)
		if len(t.roots) != 2 {
			b.Fatalf("roots=%d", len(t.roots))
		}
	}
}

func BenchmarkRefTree_500(b *testing.B) {
	h := &benchHost{refsOut: []byte(makeBenchRefsOutput(500))}
	refs, err := (Git{Host: h}).Refs("/repo")
	if err != nil {
		b.Fatal(err)
	}
	all := make([]Ref, 0, 500)
	all = append(all, refs.Branches...)
	all = append(all, refs.Remotes...)
	all = append(all, refs.Tags...)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		nodes := newRefTree(all, false)
		if len(nodes) == 0 {
			b.Fatal("empty tree")
		}
	}
}

func BenchmarkFilterRefs_500(b *testing.B) {
	h := &benchHost{refsOut: []byte(makeBenchRefsOutput(500))}
	refs, err := (Git{Host: h}).Refs("/repo")
	if err != nil {
		b.Fatal(err)
	}
	all := make([]Ref, 0, 500)
	all = append(all, refs.Branches...)
	all = append(all, refs.Remotes...)
	all = append(all, refs.Tags...)
	tree := newRefTree(all, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		kept := filterRefs(tree, "branch-1")
		if len(kept) == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkLineHunks_2000Lines(b *testing.B) {
	before, after := makeBenchTextPair(2000)
	a := bytes.Split(before, []byte("\n"))
	bb := bytes.Split(after, []byte("\n"))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hunks := lineHunks(a, bb)
		if len(hunks) == 0 {
			b.Fatal("expected hunks")
		}
	}
}

func BenchmarkIgnoreWhitespaceBefore_2000Lines(b *testing.B) {
	before, after := makeBenchTextPair(2000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := ignoreWhitespaceBefore(before, after)
		if len(out) == 0 {
			b.Fatal("empty output")
		}
	}
}

func BenchmarkLineStats_2000Lines(b *testing.B) {
	before, after := makeBenchTextPair(2000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		add, del := lineStats(before, after)
		if add == 0 && del == 0 {
			b.Fatal("expected changes")
		}
	}
}

func BenchmarkParseConflictBlocks_2000Lines(b *testing.B) {
	text := makeBenchConflictText(2000, 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		blocks := ParseConflictBlocks(text)
		if len(blocks) < 20 {
			b.Fatalf("blocks=%d", len(blocks))
		}
	}
}

func BenchmarkRefsKey_500Refs(b *testing.B) {
	h := &benchHost{refsOut: []byte(makeBenchRefsOutput(500))}
	refs, err := (Git{Host: h}).Refs("/repo")
	if err != nil {
		b.Fatal(err)
	}
	v := New(Options{Dispatch: func(fn func()) { fn() }})
	v.path = "/repo"
	v.repo.refs = refs
	v.repo.refTrees = newRefTrees(refs, false, false, false)
	v.repo.github = map[string]bool{"origin": true, "upstream": true, "fork": true}
	v.repo.checkouts = []Checkout{
		{Path: "/repo", Branch: "main", Head: benchHash(0)},
		{Path: "/repo-wt2", Branch: "feature/wt2", Head: benchHash(5)},
	}
	v.current.changes.Files = makeBenchFiles(100)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := v.refsKey()
		if len(k) == 0 {
			b.Fatal("empty refsKey")
		}
	}
}

func newBenchViewHost(commitCount, refCount int) *benchHost {
	head := benchHash(0)
	return &benchHost{
		head:       head,
		logOut:     []byte(makeBenchLogOutput(commitCount)),
		refsOut:    []byte(makeBenchRefsOutput(refCount)),
		worktrees:  []byte("worktree /repo\x00HEAD " + head + "\x00branch refs/heads/main\x00\x00worktree /repo-wt2\x00HEAD " + benchHash(5) + "\x00branch refs/heads/feature/wt2\x00\x00"),
		remotesOut: []byte("origin\thttps://github.com/org/repo.git (fetch)\nupstream\thttps://github.com/up/repo.git (fetch)\nfork\tgit@github.com:me/repo.git (fetch)\n"),
	}
}

func BenchmarkViewHistorySelectCommit_1500(b *testing.B) {
	h := newBenchViewHost(1500, 150)
	var v *View
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch:           cx.Post,
			Host:               h,
			HideCurrentChanges: true,
		})
		v.Bind(cx)
		cx.Cleanup(v.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{v.Node()}}
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	v.SetPath("/repo")
	app.WaitUntil(10*time.Second, func() bool {
		return !v.Loading() && v.repo.loaded && len(v.repo.commits) == 1500
	})
	hashA := v.repo.commits[10].Hash
	hashB := v.repo.commits[1400].Hash
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			v.selectCommit(hashA)
		} else {
			v.selectCommit(hashB)
		}
		app.Settle()
	}
}

func BenchmarkViewShowCommit_1500(b *testing.B) {
	h := newBenchViewHost(1500, 150)
	var v *View
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch:           cx.Post,
			Host:               h,
			HideCurrentChanges: true,
		})
		v.Bind(cx)
		cx.Cleanup(v.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{v.Node()}}
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	v.SetPath("/repo")
	app.WaitUntil(10*time.Second, func() bool {
		return !v.Loading() && v.repo.loaded && len(v.repo.commits) == 1500
	})
	hashA := v.repo.commits[10].Hash
	hashB := v.repo.commits[1400].Hash
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			v.showCommit(hashA)
		} else {
			v.showCommit(hashB)
		}
		app.Settle()
	}
}

func BenchmarkPickLines_2000Lines(b *testing.B) {
	before, after := makeBenchTextPair(2000)
	region := diff.Region{
		Old: []int{100, 101, 102, 500, 501, 502, 900, 901, 902},
		New: []int{100, 101, 102, 103, 501, 502, 503, 504},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := pickLines(before, after, func(side diffSide, line int) bool {
			return inRegion(region, side, line)
		})
		if len(out) == 0 {
			b.Fatal("empty output")
		}
	}
}

func BenchmarkLineHunks_5000Lines(b *testing.B) {
	before, after := makeBenchTextPair(5000)
	a := bytes.Split(before, []byte("\n"))
	bb := bytes.Split(after, []byte("\n"))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hunks := lineHunks(a, bb)
		if len(hunks) == 0 {
			b.Fatal("expected hunks")
		}
	}
}

func BenchmarkRefsSignature_500Refs(b *testing.B) {
	h := &benchHost{refsOut: []byte(makeBenchRefsOutput(500))}
	refs, err := (Git{Host: h}).Refs("/repo")
	if err != nil {
		b.Fatal(err)
	}
	checkouts := []Checkout{
		{Path: "/repo", Branch: "main", Head: benchHash(0)},
		{Path: "/repo-wt2", Branch: "feature/wt2", Head: benchHash(5)},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sig := refsSignature(refs, checkouts, false, nil)
		if len(sig) == 0 {
			b.Fatal("empty sig")
		}
	}
}

func BenchmarkGitWorktreeStatus_500(b *testing.B) {
	nsStaged, stStaged := makeBenchDiffOutputs(200)
	nsUnstaged, stUnstaged := makeBenchDiffOutputs(250)
	var untracked bytes.Buffer
	files := make(map[string][]byte, 50)
	sample := bytes.Repeat([]byte("line of code\n"), 40)
	for i := 0; i < 50; i++ {
		rel := fmt.Sprintf("pkg/newmod%02d/untracked_%03d.go", i%10, i)
		untracked.WriteString(rel)
		untracked.WriteByte(0)
		files["/repo/"+rel] = sample
	}
	h := &benchHost{
		head:           benchHash(0),
		diffCachedNS:   nsStaged,
		diffCachedStat: stStaged,
		diffNS:         nsUnstaged,
		diffStat:       stUnstaged,
		untrackedOut:   untracked.Bytes(),
		files:          files,
	}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ch, err := g.WorktreeStatus("/repo")
		if err != nil || len(ch.Files) != 500 {
			b.Fatalf("files=%d err=%v", len(ch.Files), err)
		}
	}
}

func BenchmarkGitRemotes_500Refs(b *testing.B) {
	var raw strings.Builder
	for i := 0; i < 500; i++ {
		if i%2 == 0 {
			fmt.Fprintf(&raw, "refs/heads/feature/b-%03d\x00origin\x00refs/heads/feature/b-%03d\n", i, i)
		} else {
			remote := "origin"
			if i%5 == 1 {
				remote = "upstream"
			}
			fmt.Fprintf(&raw, "refs/remotes/%s/release/r-%03d\x00\x00\n", remote, i)
		}
	}
	h := &benchHost{
		refsOut:        []byte(raw.String()),
		remoteNamesOut: []byte("origin\nupstream\nfork\n"),
	}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, err := g.Remotes("/repo")
		if err != nil || len(r.Local) != 250 {
			b.Fatalf("local=%d err=%v", len(r.Local), err)
		}
	}
}

func BenchmarkGitStashes_200(b *testing.B) {
	var raw strings.Builder
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.FixedZone("", 8*3600))
	for i := 0; i < 200; i++ {
		ts := baseTime.Add(-time.Duration(i) * time.Hour).Format(time.RFC3339)
		fmt.Fprintf(&raw, "%s\x00stash@{%d}\x00WIP on feature/topic-%d: work in progress\x00%s\n", benchHash(i), i, i, ts)
	}
	h := &benchHost{stashesOut: []byte(raw.String())}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st, err := g.Stashes("/repo")
		if err != nil || len(st) != 200 {
			b.Fatalf("stashes=%d err=%v", len(st), err)
		}
	}
}

func BenchmarkViewHistorySelectCommitDetailsOpen_1500(b *testing.B) {
	h := newBenchViewHost(1500, 150)
	var v *View
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch:           cx.Post,
			Host:               h,
			HideCurrentChanges: true,
			State:              State{DetailsOpen: true},
		})
		v.Bind(cx)
		cx.Cleanup(v.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{v.Node()}}
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	v.SetPath("/repo")
	app.WaitUntil(10*time.Second, func() bool {
		return !v.Loading() && v.repo.loaded && len(v.repo.commits) == 1500
	})
	hashA := v.repo.commits[9].Hash
	hashB := v.repo.commits[1398].Hash
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			v.selectCommit(hashA)
		} else {
			v.selectCommit(hashB)
		}
		app.Settle()
	}
}

func BenchmarkViewDiffViewInvalidate_IgnoreWS(b *testing.B) {
	before, after := makeBenchTextPair(1500)
	h := newBenchViewHost(50, 10)
	h.diffNS = []byte("M\x00pkg/handler.go\x00")
	h.diffStat = []byte("25\t20\tpkg/handler.go\x00")
	h.blobs = map[string][]byte{":pkg/handler.go": before}
	h.files = map[string][]byte{"/repo/pkg/handler.go": after}
	var v *View
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch: cx.Post,
			Host:     h,
			State:    State{DiffIgnoreWhitespace: true},
		})
		v.Bind(cx)
		cx.Cleanup(v.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{v.Node()}}
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	v.SetPath("/repo")
	app.WaitUntil(10*time.Second, func() bool {
		return !v.Loading() && v.current.loaded && v.current.compared && len(v.current.before) > 0
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.invalidate()
		app.Settle()
	}
}

func TestParseCommitsRFC3339Timestamps(t *testing.T) {
	cases := []string{
		"2026-06-01T12:00:00Z",
		"2026-06-01T12:00:00+08:00",
		"2026-06-01T12:00:00-05:30",
		"2024-02-29T23:59:59+00:00",
		"2026-06-01T12:00:00.123456Z",
	}
	for i, tc := range cases {
		h := benchHash(i)
		raw := h + "\x1f" + h[:8] + "\x1f\x1f\x1fAlice\x1falice@example.com\x1f" + tc + "\x1fAlice\x1falice@example.com\x1f" + tc + "\x1f\x1fsubject\x1f\x00"
		commits := parseCommits(raw)
		if len(commits) != 1 {
			t.Fatalf("%q: len=%d", tc, len(commits))
		}
		want, err := time.Parse(time.RFC3339, tc)
		if err != nil {
			t.Fatalf("%q: %v", tc, err)
		}
		if !commits[0].AuthorDate.Equal(want) || commits[0].AuthorDate.Hour() != want.Hour() {
			t.Errorf("%q: got=%v want=%v", tc, commits[0].AuthorDate, want)
		}
	}
}

func TestContainsFoldPreparedMatchesToLower(t *testing.T) {
	pairs := [][2]string{
		{"Hello World", "world"},
		{"Hello World", "HELLO"},
		{"Hello World", "xyz"},
		{"feat(Core): Refactor", "core): ref"},
		{"Café Résumé", "café"},
		{"aaa\u212a", "k"},       // Kelvin sign lowercases to 'k'
		{"\u0130", "i\u0307"},    // Turkish capital I with dot
		{"short", "longerquery"}, // shorter ASCII
		{"", ""},
		{"abc", ""},
	}
	for _, p := range pairs {
		q := strings.ToLower(p[1])
		got := containsFoldPrepared(p[0], q, isASCII(q))
		want := strings.Contains(strings.ToLower(p[0]), q)
		if got != want {
			t.Errorf("containsFoldPrepared(%q, %q) = %v, want %v", p[0], p[1], got, want)
		}
	}
}

func TestRefsKeyDeterministicAcrossMultipleRemotes(t *testing.T) {
	h := &benchHost{refsOut: []byte(makeBenchRefsOutput(60))}
	refs, err := (Git{Host: h}).Refs("/repo")
	if err != nil {
		t.Fatal(err)
	}
	v := New(Options{Dispatch: func(fn func()) { fn() }})
	v.path = "/repo"
	v.repo.refs = refs
	v.repo.refTrees = newRefTrees(refs, false, false, false)
	v.repo.github = map[string]bool{"origin": true, "upstream": true, "fork": true, "mirror": false}
	first := v.refsKey()
	for range 32 {
		if got := v.refsKey(); got != first {
			t.Fatalf("refsKey was non-deterministic")
		}
	}
}

func TestParseConflictBlocksEdgeCases(t *testing.T) {
	// Plain text only.
	if b := ParseConflictBlocks("hello\nworld\n"); len(b) != 1 || b[0].IsConflict || b[0].Text != "hello\nworld\n" {
		t.Fatalf("plain: %+v", b)
	}
	// Diff3 conflict + trailing context.
	src := "pre\r\n<<<<<<< HEAD\r\nours\r\n||||||| base\r\nbase\r\n=======\r\ntheirs\r\n>>>>>>> topic\r\npost"
	blocks := ParseConflictBlocks(src)
	if len(blocks) != 3 || blocks[0].Text != "pre\r\n" || !blocks[1].IsConflict ||
		blocks[1].OursLabel != "HEAD" || blocks[1].TheirsLabel != "topic" ||
		blocks[1].Ours != "ours\r\n" || blocks[1].Base != "base\r\n" || blocks[1].Theirs != "theirs\r\n" ||
		blocks[2].Text != "post" {
		t.Fatalf("diff3: %+v", blocks)
	}
	// Unterminated conflict stays plain.
	unterm := "a\n<<<<<<< HEAD\nours\n=======\ntheirs\n"
	blocks = ParseConflictBlocks(unterm)
	if len(blocks) != 1 || blocks[0].IsConflict || blocks[0].Text != unterm {
		t.Fatalf("unterminated: %+v", blocks)
	}
}

func refEditDistance(a, b [][]byte) int {
	n, m := len(a), len(b)
	dp := make([]int, m+1)
	for j := 0; j <= m; j++ {
		dp[j] = j
	}
	for i := 1; i <= n; i++ {
		prev := dp[0]
		dp[0] = i
		for j := 1; j <= m; j++ {
			tmp := dp[j]
			if bytes.Equal(a[i-1], b[j-1]) {
				dp[j] = prev
			} else {
				dp[j] = 1 + min(dp[j], dp[j-1])
			}
			prev = tmp
		}
	}
	return dp[m]
}

func TestLineHunksLinearParity(t *testing.T) {
	vocab := [][]byte{
		[]byte("alpha"), []byte("beta"), []byte("gamma"), []byte("delta"),
		[]byte("epsilon"), []byte("zeta"), []byte(""), []byte("  spaced  "),
	}
	check := func(name string, a, b [][]byte) {
		t.Helper()
		hunks := lineHunks(a, b)
		wantD := refEditDistance(a, b)
		// Apply hunks to a and verify it reproduces b exactly and edit cost == wantD.
		var rebuilt [][]byte
		atA, atB := 0, 0
		cost := 0
		for _, h := range hunks {
			if h.OldStart < atA || h.OldEnd < h.OldStart || h.OldEnd > len(a) ||
				h.NewStart < atB || h.NewEnd < h.NewStart || h.NewEnd > len(b) {
				t.Fatalf("%s: invalid hunk %+v (atA=%d atB=%d lenA=%d lenB=%d)", name, h, atA, atB, len(a), len(b))
			}
			if h.OldStart-atA != h.NewStart-atB {
				t.Fatalf("%s: misaligned gap before %+v", name, h)
			}
			for atA < h.OldStart {
				if !bytes.Equal(a[atA], b[atB]) {
					t.Fatalf("%s: unequal line in gap at a[%d]=%q b[%d]=%q", name, atA, a[atA], atB, b[atB])
				}
				rebuilt = append(rebuilt, a[atA])
				atA++
				atB++
			}
			cost += (h.OldEnd - h.OldStart) + (h.NewEnd - h.NewStart)
			rebuilt = append(rebuilt, b[h.NewStart:h.NewEnd]...)
			atA, atB = h.OldEnd, h.NewEnd
		}
		if len(a)-atA != len(b)-atB {
			t.Fatalf("%s: misaligned trailing gap atA=%d lenA=%d atB=%d lenB=%d", name, atA, len(a), atB, len(b))
		}
		for atA < len(a) {
			if !bytes.Equal(a[atA], b[atB]) {
				t.Fatalf("%s: unequal trailing line a[%d]=%q b[%d]=%q", name, atA, a[atA], atB, b[atB])
			}
			rebuilt = append(rebuilt, a[atA])
			atA++
			atB++
		}
		if len(rebuilt) != len(b) {
			t.Fatalf("%s: rebuilt len=%d want=%d", name, len(rebuilt), len(b))
		}
		for i := range b {
			if !bytes.Equal(rebuilt[i], b[i]) {
				t.Fatalf("%s: rebuilt[%d]=%q want=%q", name, i, rebuilt[i], b[i])
			}
		}
		if cost != wantD {
			t.Fatalf("%s: edit cost=%d want=%d (hunks=%+v)", name, cost, wantD, hunks)
		}
	}

	// Targeted edge cases.
	check("empty", nil, nil)
	check("insert-only", nil, vocab[:4])
	check("delete-only", vocab[:4], nil)
	check("single-replace", [][]byte{[]byte("a")}, [][]byte{[]byte("b")})
	check("1x30", [][]byte{[]byte("alpha")}, bytes.Split(bytes.Repeat([]byte("beta\n"), 30), []byte("\n")))
	check("30x1", bytes.Split(bytes.Repeat([]byte("beta\n"), 30), []byte("\n")), [][]byte{[]byte("alpha")})

	// 250 deterministic randomized cases covering skewed sizes and repeats.
	var seed uint64 = 0x9e3779b97f4a7c15
	next := func(bound int) int {
		seed = seed*6364136223846793005 + 1442695040888963407
		return int((seed >> 33) % uint64(bound))
	}
	for tc := 0; tc < 250; tc++ {
		n := next(45)
		m := next(45)
		k := 2 + next(len(vocab)-1)
		a := make([][]byte, n)
		b := make([][]byte, m)
		for i := range a {
			a[i] = vocab[next(k)]
		}
		for j := range b {
			b[j] = vocab[next(k)]
		}
		check(fmt.Sprintf("rand-%d", tc), a, b)
	}
}

func TestLineStatsParity(t *testing.T) {
	cases := [][2]string{
		{"", ""},
		{"", "\n"},
		{"\n", ""},
		{"\n", "\n"},
		{"\n\n", "\n"},
		{"a\nb\nc\n", "a\nb\nc\n"},
		{"a\nb\nc", "a\nb\nc\n"},
		{"a\nb\nc\n", "a\nB\nc\nd\n"},
		{"a\r\nb\r\nc\r\n", "a\r\nB\r\nc\r\n"},
		{"x\ny\nz\n", "p\nq\nr\n"},
		{"a\nb\n", "a\n\n"},
		{"same\nsame\ndiff1\nsame\n", "same\nsame\ndiff2\ndiff3\nsame\n"},
	}
	for _, tc := range cases {
		gotA, gotD := lineStats([]byte(tc[0]), []byte(tc[1]))
		a, b := splitLines([]byte(tc[0])), splitLines([]byte(tc[1]))
		d := refEditDistance(a, b)
		wantA := (d + len(b) - len(a)) / 2
		wantD := d - wantA
		if gotA != wantA || gotD != wantD {
			t.Errorf("lineStats(%q, %q) = (+%d, -%d), want (+%d, -%d)", tc[0], tc[1], gotA, gotD, wantA, wantD)
		}
	}
}

func TestIgnoreWhitespaceBeforeParity(t *testing.T) {
	before := []byte("same\n  foo(a, b)\n\u00a0bar\t=\t1\nreal_old\nend\n")
	after := []byte("same\nfoo(a,  b)\nbar = 1\nreal_new\nend\n")
	got := ignoreWhitespaceBefore(before, after)
	want := "same\nfoo(a,  b)\nbar = 1\nreal_old\nend\n"
	if string(got) != want {
		t.Fatalf("ignoreWhitespaceBefore =\n%q\nwant:\n%q", string(got), want)
	}
}

func TestFormatCommitDateMatchesTimeFormat(t *testing.T) {
	zones := []*time.Location{time.UTC, time.FixedZone("JST", 9*3600), time.FixedZone("EST", -5*3600)}
	for _, z := range zones {
		for _, ts := range []time.Time{
			time.Date(1999, 12, 31, 23, 59, 0, 0, z),
			time.Date(2024, 2, 29, 0, 5, 0, 0, z),
			time.Date(2026, 6, 1, 12, 34, 56, 0, z),
		} {
			got := formatCommitDate(ts)
			want := ts.Local().Format("2006-01-02 15:04")
			if got != want {
				t.Errorf("formatCommitDate(%v) = %q, want %q", ts, got, want)
			}
		}
	}
}

func TestParseBlameParity(t *testing.T) {
	raw := makeBenchBlameOutput(120)
	lines := parseBlame(raw)
	if len(lines) != 120 {
		t.Fatalf("len=%d", len(lines))
	}
	for i, l := range lines {
		wantText := fmt.Sprintf("func line%d(x int) int { return x + %d }", i, i)
		if l.Text != wantText {
			t.Fatalf("line %d text=%q want=%q", i, l.Text, wantText)
		}
		wantHash := benchHash(i % 40)
		if l.Hash != wantHash || l.Short != wantHash[:8] {
			t.Fatalf("line %d hash=%q short=%q", i, l.Hash, l.Short)
		}
		if l.Author == "" || l.AuthorEmail == "" || l.Date.IsZero() {
			t.Fatalf("line %d incomplete metadata: %+v", i, l)
		}
	}
}

func BenchmarkGitWorktreeFiles_1000(b *testing.B) {
	var raw bytes.Buffer
	files := make(map[string][]byte, 1000)
	for i := 0; i < 1000; i++ {
		rel := fmt.Sprintf("pkg/service%02d/internal/sub%d/file_%04d.go", i%20, i%5, i)
		raw.WriteString(rel)
		raw.WriteByte(0)
		files["/repo/"+rel] = []byte("package sub\n")
	}
	h := &benchHost{
		untrackedOut: raw.Bytes(),
		files:        files,
	}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ch, err := g.WorktreeFiles("/repo")
		if err != nil || len(ch.Files) != 1000 {
			b.Fatalf("files=%d err=%v", len(ch.Files), err)
		}
	}
}

func BenchmarkGitCommitFiles_1000(b *testing.B) {
	var raw bytes.Buffer
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&raw, "pkg/service%02d/internal/sub%d/file_%04d.go\x00", i%20, i%5, i)
	}
	h := &benchHost{lsTreeOut: raw.Bytes()}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ch, err := g.CommitFiles("/repo", benchHash(0))
		if err != nil || len(ch.Files) != 1000 {
			b.Fatalf("files=%d err=%v", len(ch.Files), err)
		}
	}
}

func BenchmarkViewTextLookup(b *testing.B) {
	v := New(Options{Language: "zh-Hans", Dispatch: func(fn func()) { fn() }})
	keys := []string{"commit", "stage_change", "unstage_change", "all_commits", "current_changes", "branches", "tags", "stashes"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, k := range keys {
			if v.text(k) == "" {
				b.Fatal("empty text")
			}
		}
	}
}

func BenchmarkAvatarHash(b *testing.B) {
	emails := []string{
		"Alice.Dev@Example.COM",
		"  bob.builder@company.org  ",
		"carol@github.com",
		"david+tag@example.net",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, e := range emails {
			if len(avatarHash(e)) != 64 {
				b.Fatal("bad hash")
			}
		}
	}
}

func BenchmarkParseSubmoduleStatus_100(b *testing.B) {
	var cfg, st strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&cfg, "submodule.mod%03d.path libs/mod%03d\n", i, i)
		fmt.Fprintf(&cfg, "submodule.mod%03d.url https://github.com/org/mod%03d.git\n", i, i)
		prefix := ' '
		switch i % 4 {
		case 1:
			prefix = '+'
		case 2:
			prefix = '-'
		case 3:
			prefix = 'U'
		}
		fmt.Fprintf(&st, "%c%s libs/mod%03d (v1.%d.0)\n", prefix, benchHash(i), i, i)
	}
	cfgRaw, stRaw := cfg.String(), st.String()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		urls := parseGitmodulesConfig(cfgRaw)
		subs := parseSubmoduleStatus(stRaw, urls)
		if len(subs) != 100 {
			b.Fatalf("subs=%d", len(subs))
		}
	}
}

func BenchmarkViewCurrentChangesInvalidate_200Files(b *testing.B) {
	nsStaged, stStaged := makeBenchDiffOutputs(80)
	nsUnstaged, stUnstaged := makeBenchDiffOutputs(120)
	before, after := makeBenchTextPair(200)
	h := newBenchViewHost(500, 100)
	h.diffCachedNS = nsStaged
	h.diffCachedStat = stStaged
	h.diffNS = nsUnstaged
	h.diffStat = stUnstaged
	h.blobs = map[string][]byte{":pkg/service00/internal/sub0/handler_000.go": before}
	h.files = map[string][]byte{"/repo/pkg/service00/internal/sub0/handler_000.go": after}
	var v *View
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch: cx.Post,
			Host:     h,
			Language: "zh-Hans",
		})
		v.Bind(cx)
		cx.Cleanup(v.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{v.Node()}}
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	v.SetPath("/repo")
	app.WaitUntil(10*time.Second, func() bool {
		return !v.Loading() && v.current.loaded && len(v.current.changes.Files) == 200
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.invalidate()
		app.Settle()
	}
}

func BenchmarkViewCommitBoxTyping_200Files(b *testing.B) {
	nsStaged, stStaged := makeBenchDiffOutputs(80)
	nsUnstaged, stUnstaged := makeBenchDiffOutputs(120)
	h := newBenchViewHost(500, 100)
	h.diffCachedNS = nsStaged
	h.diffCachedStat = stStaged
	h.diffNS = nsUnstaged
	h.diffStat = stUnstaged
	var v *View
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		v = New(Options{
			Dispatch: cx.Post,
			Host:     h,
			Language: "zh-Hans",
		})
		v.Bind(cx)
		cx.Cleanup(v.Close)
		return core.View{Style: ui.FillRest, Children: []core.Node{v.Node()}}
	}, nsgotest.Size(1100, 760), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	v.SetPath("/repo")
	app.WaitUntil(10*time.Second, func() bool {
		return !v.Loading() && v.current.loaded && len(v.current.changes.Files) == 200
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			v.messages[v.path] = "feat(gitview): optimize hot path"
		} else {
			v.messages[v.path] = "feat(gitview): optimize hot path!"
		}
		v.edited()
		app.Settle()
	}
}

func refPickLines(old, new []byte, take func(side diffSide, line int) bool) []byte {
	a, b := bytes.Split(old, []byte("\n")), bytes.Split(new, []byte("\n"))
	var out []byte
	first := true
	appendLine := func(line []byte) {
		if !first {
			out = append(out, '\n')
		}
		first = false
		out = append(out, line...)
	}
	at := 0
	for _, h := range lineHunks(a, b) {
		for i := at; i < h.OldStart; i++ {
			appendLine(a[i])
		}
		for i := h.OldStart; i < h.OldEnd; i++ {
			if !take(sideOld, i) {
				appendLine(a[i])
			}
		}
		for i := h.NewStart; i < h.NewEnd; i++ {
			if take(sideNew, i) {
				appendLine(b[i])
			}
		}
		at = h.OldEnd
	}
	for i := at; i < len(a); i++ {
		appendLine(a[i])
	}
	return out
}

func TestPickLinesParity(t *testing.T) {
	pairs := [][2]string{
		{"", ""},
		{"a", "a"},
		{"a\nb\nc", "a\nc"},
		{"a\nb\nc\nd", "a\nc\nd"},
		{"X\nY\nZ", "\nY\nZ"},
		{"a\nX\nY\nZ", "a\n\nY\nZ"},
		{"a\n", "a\nX"},
		{"\nX", "\nY"},
		{"p1\np2\nold1\nold2\ns1\ns2\n", "p1\np2\nnew1\nnew2\nnew3\ns1\ns2\n"},
	}
	takes := []struct {
		name string
		fn   func(diffSide, int) bool
	}{
		{"all", func(diffSide, int) bool { return true }},
		{"none", func(diffSide, int) bool { return false }},
		{"oldOnly", func(s diffSide, _ int) bool { return s == sideOld }},
		{"newOnly", func(s diffSide, _ int) bool { return s == sideNew }},
		{"even", func(_ diffSide, l int) bool { return l%2 == 0 }},
	}
	for _, p := range pairs {
		for _, tk := range takes {
			got := pickLines([]byte(p[0]), []byte(p[1]), tk.fn)
			want := refPickLines([]byte(p[0]), []byte(p[1]), tk.fn)
			if !bytes.Equal(got, want) {
				t.Errorf("pickLines(%q, %q, %s) = %q, want %q", p[0], p[1], tk.name, got, want)
			}
		}
	}
}

func TestComputeHeadAncestorsAndDescendantsOutOfOrder(t *testing.T) {
	topo := parseCommits(makeBenchLogOutput(60))
	reversed := slices.Clone(topo)
	slices.Reverse(reversed)
	for _, tc := range []struct {
		name    string
		commits []Commit
		head    string
	}{
		{"topo-tip", topo, topo[0].Hash},
		{"topo-mid", topo, topo[30].Hash},
		{"topo-root", topo, topo[len(topo)-1].Hash},
		{"reversed-tip", reversed, topo[0].Hash},
		{"reversed-mid", reversed, topo[30].Hash},
		{"missing-head", topo, benchHash(99999)},
	} {
		idx := buildCommitIndex(tc.commits)
		gotA := computeHeadAncestors(tc.commits, tc.head)
		wantA := computeHeadAncestorsWithIndex(tc.commits, idx, tc.head)
		if !maps.Equal(gotA, wantA) {
			t.Errorf("%s ancestors mismatch: got %d want %d", tc.name, len(gotA), len(wantA))
		}
		gotD := computeHeadDescendants(tc.commits, tc.head)
		wantD := computeHeadDescendantsWithIndex(tc.commits, idx, tc.head)
		if !maps.Equal(gotD, wantD) {
			t.Errorf("%s descendants mismatch: got %d want %d", tc.name, len(gotD), len(wantD))
		}
	}
}

func TestParseBlameCachedFastPathEdgeCases(t *testing.T) {
	h1 := benchHash(1)
	h2 := benchHash(2)
	// Mix of --line-porcelain (full headers), --porcelain (short headers), and CRLF.
	raw := h1 + " 1 1 2\r\n" +
		"author Alice\r\n" +
		"author-mail <alice@example.com>\r\n" +
		"author-time 1700000000\r\n" +
		"filename a.go\r\n" +
		"\tline one\r\n" +
		h1 + " 2 2 1\r\n" +
		"\tline two\r\n" +
		h2 + " 3 3 1\n" +
		"author Bob\n" +
		"author-mail <bob@example.com>\n" +
		"author-time 1700000100\n" +
		"summary msg\n" +
		"filename a.go\n" +
		"\tline three\n" +
		h1 + " 4 4 1\n" +
		"author Alice\n" +
		"author-mail <alice@example.com>\n" +
		"author-time 1700000000\n" +
		"filename a.go\n" +
		"\tline four\n"
	lines := parseBlame([]byte(raw))
	if len(lines) != 4 {
		t.Fatalf("len=%d", len(lines))
	}
	wantTexts := []string{"line one", "line two", "line three", "line four"}
	wantAuthors := []string{"Alice", "Alice", "Bob", "Alice"}
	for i := range lines {
		if lines[i].Text != wantTexts[i] || lines[i].Author != wantAuthors[i] {
			t.Errorf("line %d = %+v", i, lines[i])
		}
	}
}

func TestChangeTreeCompactAndPaneAnyCache(t *testing.T) {
	p := &filePane{
		changes: Changes{
			Files: []FileChange{
				{Path: "a/b/c/file1.go", Status: 'M', Area: AreaStaged},
				{Path: "a/b/c/file2.go", Status: 'A', Area: AreaStaged},
				{Path: "x/y/file3.go", Status: 'M', Area: AreaUnstaged},
			},
		},
	}
	p.tree = newChangeTree(p.changes.Files)
	stagedRoots := p.rootsAny(AreaStaged)
	if len(stagedRoots) != 1 || stagedRoots[0].(string) != "\x00staged/a/b/c/" {
		t.Fatalf("stagedRoots = %+v", stagedRoots)
	}
	if n := p.tree.nodes["\x00staged/a/b/c/"]; n == nil || n.name != "a/b/c" {
		t.Fatalf("compacted dir = %+v", n)
	}
	unstagedRoots := p.rootsAny(AreaUnstaged)
	if len(unstagedRoots) != 1 || p.tree.nodes[unstagedRoots[0].(string)].name != "x/y" {
		t.Fatalf("unstagedRoots = %+v", unstagedRoots)
	}
}

func TestAvatarHashParity(t *testing.T) {
	emails := []string{
		"",
		"   ",
		"Alice.Dev@Example.COM",
		"  bob+tag@company.org\t\n",
		"ümlaut@example.com",
		strings.Repeat("A", 140) + "@Example.COM",
	}
	for _, e := range emails {
		got := avatarHash(e)
		sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(e))))
		want := hex.EncodeToString(sum[:])
		if got != want {
			t.Errorf("avatarHash(%q) = %q, want %q", e, got, want)
		}
	}
}

func TestAvatarInitialsParity(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   \t\n ", ""},
		{"Alice Dev", "AD"},
		{"  alice   dev  smith ", "AD"},
		{"alice", "AL"},
		{"A", "A"},
		{"日本語", "日"},
		{"张 三", "张三"},
		{"élan vital", "ÉV"},
		{"élan", "ÉL"},
	}
	for _, tc := range cases {
		if got := avatarInitials(tc.in); got != tc.want {
			t.Errorf("avatarInitials(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func BenchmarkGitCommits_2000(b *testing.B) {
	h := &benchHost{
		head:   benchHash(0),
		logOut: []byte(makeBenchLogOutput(2000)),
	}
	g := Git{Host: h}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		commits, err := g.Commits("/repo")
		if err != nil || len(commits) != 2000 {
			b.Fatalf("commits=%d err=%v", len(commits), err)
		}
	}
}

func BenchmarkAvatarInitials(b *testing.B) {
	names := []string{"Alice Dev", "Bob Builder", "charlie", "日本語", "  élan   vital  "}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, n := range names {
			if avatarInitials(n) == "" {
				b.Fatal("empty initials")
			}
		}
	}
}

func BenchmarkAvatarCacheEmailHash(b *testing.B) {
	ac := newAvatarCache(b.TempDir())
	defer ac.close()
	emails := []string{
		"Alice.Dev@Example.COM",
		"bob.builder@company.org",
		"carol@github.com",
		"david+tag@example.net",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, e := range emails {
			if len(ac.emailHash(e)) != 64 {
				b.Fatal("bad hash")
			}
		}
	}
}

func BenchmarkFileKindOf(b *testing.B) {
	names := []string{
		"README.md",
		"Dockerfile",
		"pkg/service/Handler_test.go",
		"apps/onegit/MainView.tsx",
		"Makefile",
		".env.production",
		"assets/Logo.PNG",
		"internal/config/settings.yaml",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, name := range names {
			if fileKindOf(name).icon == nil {
				b.Fatal("nil icon")
			}
		}
	}
}

func BenchmarkSpaceTabs(b *testing.B) {
	lines := []string{
		"\t\tif value := compute(x); value != nil {",
		"\t\t\treturn fmt.Errorf(\"invalid\\tstate: %v\", value)",
		"func plainNoTabs(a, b int) int { return a + b }",
		"\t//\taligned\tcomment\twith\ttabs",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, l := range lines {
			if spaceTabs(l) == "" {
				b.Fatal("empty")
			}
		}
	}
}

func TestUnicodeToLowerASCIIInvariant(t *testing.T) {
	// Verify that among all non-ASCII runes, unicode.ToLower only ever maps
	// to ASCII 'i' (U+0130) or 'k' (U+212A), which prepareFoldQuery relies on.
	for r := rune(0x80); r <= unicode.MaxRune; r++ {
		lo := unicode.ToLower(r)
		if lo < 0x80 && lo != 'i' && lo != 'k' {
			t.Fatalf("unexpected non-ASCII rune U+%04X lowercasing to ASCII %q", r, lo)
		}
	}

	queries := []string{
		"",
		"branch-1",
		"zzznomatchtoken999",
		"refactor handler",
		"akb",
		"abk",
		"bka",
		"aib",
		"ik",
		"i k",
		"k",
		"i",
		"foo",
		"日本語",
	}
	haystacks := []string{
		"",
		"a",
		"feature/branch-12",
		"feat(pkg0): refactor handler for speed",
		"FEAT(PKG0): REFACTOR HANDLER",
		"a\u212ab", // Kelvin sign -> 'k'
		"ab\u212a",
		"b\u212aa",
		"A\u0130B", // Turkish dotted I -> 'i'
		"\u0130\u212a",
		"\u0130 \u212a",
		"prefix \u212a suffix",
		"中文FOO测试",
		"中文日本語测试",
		"short",
		"UPPERCASE-BRANCH-1-TAIL",
	}
	for _, q := range queries {
		pq := prepareFoldQuery(strings.ToLower(q))
		for _, s := range haystacks {
			want := strings.Contains(strings.ToLower(s), strings.ToLower(q))
			got := pq.contains(s)
			if got != want {
				t.Errorf("prepareFoldQuery(%q).contains(%q) = %v, want %v", q, s, got, want)
			}
		}
	}
}

func TestIndexBlameTabLineEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", -1},
		{"\tline0\n", 0},
		{"header\twith\ttab\nno tab line\n", -1},
		{"header\twith\ttab\n\tsource\n", 16},
		{"a\nb\n\t", 4},
		{"no newline or tab", -1},
		{"abc\tdef", -1},
	}
	for _, tc := range cases {
		got := indexBlameTabLine([]byte(tc.in))
		if got != tc.want {
			t.Errorf("indexBlameTabLine(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestEqualIgnoreWhitespaceParity(t *testing.T) {
	samples := []string{
		"",
		"   \t\r\n\v\f",
		"abc",
		" a b c ",
		"\ta\t\tb\r\nc",
		"\u00a0foo\u3000bar\t=\t1",
		"foo bar = 1",
		"foobar=1",
		"中文 测试",
		"中文\u3000测试",
		"a\xffb",
		" a \xff b ",
		"a\ufffdb",
		"different",
	}
	for _, a := range samples {
		sa := stripWhitespace([]byte(a))
		for _, b := range samples {
			sb := stripWhitespace([]byte(b))
			want := bytes.Equal(sa, sb)
			got := equalIgnoreWhitespace([]byte(a), []byte(b))
			if got != want {
				t.Errorf("equalIgnoreWhitespace(%q, %q) = %v, want %v", a, b, got, want)
			}
		}
	}
}

func TestIgnoreWhitespaceBeforeEdgeCases(t *testing.T) {
	refIgnoreWS := func(before, after []byte) []byte {
		a := bytes.Split(before, []byte("\n"))
		b := bytes.Split(after, []byte("\n"))
		na := make([][]byte, len(a))
		nb := make([][]byte, len(b))
		for i := range a {
			na[i] = stripWhitespace(a[i])
		}
		for i := range b {
			nb[i] = stripWhitespace(b[i])
		}
		atA, atB := 0, 0
		for _, h := range lineHunks(na, nb) {
			for atA < h.OldStart && atB < h.NewStart {
				if !bytes.Equal(a[atA], b[atB]) {
					a[atA] = b[atB]
				}
				atA++
				atB++
			}
			atA, atB = h.OldEnd, h.NewEnd
		}
		for atA < len(a) && atB < len(b) {
			if !bytes.Equal(a[atA], b[atB]) {
				a[atA] = b[atB]
			}
			atA++
			atB++
		}
		return bytes.Join(a, []byte("\n"))
	}

	// Leading/trailing whitespace-only diffs, shifted blocks, and duplicate braces.
	cases := [][2]string{
		{"  lead\nmid\n  tail", "lead\nmid\ntail  "},
		{"  lead\nold1\n}\n}\n  tail", "lead\nnew1\nnew2\n}\n}\ntail  "},
		{"a\nb\nc\n", "a\nb\nc\n"},
		{"  a  \n  b  \n", "a\nb\n"},
	}
	for i, tc := range cases {
		got := ignoreWhitespaceBefore([]byte(tc[0]), []byte(tc[1]))
		want := refIgnoreWS([]byte(tc[0]), []byte(tc[1]))
		if !bytes.Equal(got, want) {
			t.Errorf("case %d: got %q, want %q", i, got, want)
		}
	}
	before, after := makeBenchTextPair(600)
	got := ignoreWhitespaceBefore(before, after)
	want := refIgnoreWS(before, after)
	if !bytes.Equal(got, want) {
		t.Fatalf("makeBenchTextPair(600) mismatch: len got=%d want=%d", len(got), len(want))
	}
}

func TestParseBlameHashCacheCollision(t *testing.T) {
	// Two distinct 40-char SHAs sharing identical trailing bytes to collide in hashCache.
	h1 := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa123"
	h2 := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb123"
	raw := h1 + " 1 1 1\n" +
		"author Alice\n" +
		"author-mail <alice@example.com>\n" +
		"author-time 1700000000\n" +
		"filename a.go\n" +
		"\tline one\n" +
		h2 + " 2 2 1\n" +
		"author Bob\n" +
		"author-mail <bob@example.com>\n" +
		"author-time 1700000100\n" +
		"filename a.go\n" +
		"\tline two\n" +
		h1 + " 3 3 1\n" +
		"\tline three\n" +
		h2 + " 4 4 1\n" +
		"\tline four\n"
	lines := parseBlame([]byte(raw))
	if len(lines) != 4 {
		t.Fatalf("len=%d", len(lines))
	}
	wantHashes := []string{h1, h2, h1, h2}
	wantAuthors := []string{"Alice", "Bob", "Alice", "Bob"}
	for i := range lines {
		if lines[i].Hash != wantHashes[i] || lines[i].Author != wantAuthors[i] {
			t.Errorf("line %d = %+v, want hash=%s author=%s", i, lines[i], wantHashes[i], wantAuthors[i])
		}
	}
}

func TestLineHunksAndStatsUnmatchedParity(t *testing.T) {
	// Exercise unmatched-line elimination, common prefix/suffix compaction,
	// and exact edit distance reconstruction.
	cases := [][2]string{
		{"u1\nu2\nkeep1\nkeep2\nu3\nkeep3\nu4", "v1\nkeep1\nv2\nv3\nkeep2\nkeep3\nv4"},
		{"a\nb\nc", "x\ny\nz"},
		{"a\nb\nc", "a\nb\nc"},
		{"x\na\nb\ny", "a\nb"},
		{"a\nb", "x\na\nb\ny"},
		{"", "a\nb"},
		{"a\nb", ""},
	}
	for ci, tc := range cases {
		a := bytes.Split([]byte(tc[0]), []byte("\n"))
		b := bytes.Split([]byte(tc[1]), []byte("\n"))
		hunks := lineHunks(a, b)
		// Reconstruct b from a using hunks and verify exact match and minimal edit count.
		var out [][]byte
		at := 0
		added, deleted := 0, 0
		for _, h := range hunks {
			out = append(out, a[at:h.OldStart]...)
			out = append(out, b[h.NewStart:h.NewEnd]...)
			deleted += h.OldEnd - h.OldStart
			added += h.NewEnd - h.NewStart
			at = h.OldEnd
		}
		out = append(out, a[at:]...)
		if !bytes.Equal(bytes.Join(out, []byte("\n")), []byte(tc[1])) {
			t.Errorf("case %d: hunk reconstruction mismatch", ci)
		}
		gotAdd, gotDel := lineStats([]byte(tc[0]), []byte(tc[1]))
		if tc[0] != "" && tc[1] != "" {
			if gotAdd != added || gotDel != deleted {
				t.Errorf("case %d: lineStats=(%d,%d) hunks=(%d,%d)", ci, gotAdd, gotDel, added, deleted)
			}
		}
	}
}
