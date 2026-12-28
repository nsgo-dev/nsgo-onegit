package customcmd

import "testing"

func BenchmarkExpandForShell(b *testing.B) {
	ctx := Context{
		RepoPath:      "/workspace/nsgo-onegit",
		WorktreePath:  "/workspace/nsgo-onegit",
		Branch:        "feature/perf pass 2",
		SHA:           "0123456789abcdef0123456789abcdef01234567",
		RefName:       "feature/perf pass 2",
		RemoteName:    "origin",
		FilePath:      "gitview/linediff.go",
		SelectedFiles: []string{"gitview/linediff.go", "gitview/git.go", "gitview/history.go"},
		UserInputs:    map[string]string{"tag": "v1.2.3"},
	}
	tmpl := `git log -n 5 "${branch}" -- ${files} && echo "${input:tag}" "$sha" $short_sha`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := ExpandForShell(tmpl, ctx, ShellSH)
		if err != nil || out == "" {
			b.Fatalf("err=%v out=%q", err, out)
		}
	}
}

func BenchmarkExpandURL(b *testing.B) {
	ctx := Context{
		Branch:     "feature/perf-pass2",
		SHA:        "0123456789abcdef0123456789abcdef01234567",
		FilePath:   "gitview/linediff.go",
		UserInputs: map[string]string{"query": "hello world"},
	}
	tmpl := "https://github.com/nsgo-dev/nsgo-onegit/blob/${branch}/${file}?q=${input:query}#L10"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := ExpandURL(tmpl, ctx)
		if err != nil || out == "" {
			b.Fatalf("err=%v out=%q", err, out)
		}
	}
}
