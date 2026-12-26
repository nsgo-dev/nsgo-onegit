package hosting

import "testing"

func BenchmarkFindLinks(b *testing.B) {
	rules := append(DefaultIssueRules(RepoRef{
		Provider: ProviderGitLab,
		WebURL:   "https://gitlab.com/org/project",
	}), IssueRule{
		Pattern:     `\b(PROJ-\d+)\b`,
		URLTemplate: "https://jira.example.com/browse/$1",
	})
	text := "feat(core): optimize history layout and diff rendering\n\nFixes #1234, relates to !567 and PROJ-8901.\nAlso references #42 and PROJ-9999 in follow-up notes."
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		links := FindLinks(text, rules)
		if len(links) != 5 {
			b.Fatalf("links=%d", len(links))
		}
	}
}
