package gitview

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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
	head       string
	logOut     []byte
	refsOut    []byte
	diffNS     []byte
	diffStat   []byte
	blameOut   []byte
	worktrees  []byte
	remotesOut []byte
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
		if slices.Contains(args, "--git-common-dir") || slices.Contains(args, "--git-dir") {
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
		return write(h.remotesOut)
	case "log":
		return write(h.logOut)
	case "blame":
		return write(h.blameOut)
	case "diff":
		if slices.Contains(args, "--name-status") {
			return write(h.diffNS)
		}
		if slices.Contains(args, "--numstat") {
			return write(h.diffStat)
		}
		return 0, nil
	case "stash", "ls-files", "submodule":
		return 0, nil
	default:
		return 1, nil
	}
}

func (h *benchHost) LookPath(context.Context, string) (string, error)             { return "", fs.ErrNotExist }
func (h *benchHost) ReadFile(context.Context, string) ([]byte, error)             { return nil, fs.ErrNotExist }
func (h *benchHost) WriteFile(context.Context, string, []byte, fs.FileMode) error { return nil }
func (h *benchHost) Stat(context.Context, string) (host.FileInfo, error) {
	return host.FileInfo{}, fs.ErrNotExist
}
func (h *benchHost) Lstat(context.Context, string) (host.FileInfo, error) {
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

func TestParseRFC3339FastMatchesStdlib(t *testing.T) {
	cases := []string{
		"2026-06-01T12:00:00Z",
		"2026-06-01T12:00:00+08:00",
		"2026-06-01T12:00:00-05:30",
		"2024-02-29T23:59:59+00:00",
		"2026-06-01T12:00:00.123456Z",
		"2025-02-29T00:00:00Z",
		"not-a-timestamp",
		"",
	}
	for _, tc := range cases {
		got, gotErr := parseRFC3339Fast(tc)
		want, wantErr := time.Parse(time.RFC3339, tc)
		if (gotErr != nil) != (wantErr != nil) {
			t.Errorf("%q: err=%v wantErr=%v", tc, gotErr, wantErr)
			continue
		}
		if gotErr == nil {
			if !got.Equal(want) || got.Hour() != want.Hour() || got.Weekday() != want.Weekday() {
				t.Errorf("%q: got=%v want=%v", tc, got, want)
			}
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
