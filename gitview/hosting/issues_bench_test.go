package hosting

import (
	"bytes"
	"fmt"
	"reflect"
	"regexp"
	"testing"
)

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

func BenchmarkFindLinksNoMatch(b *testing.B) {
	rules := DefaultIssueRules(RepoRef{
		Provider: ProviderGitHub,
		WebURL:   "https://github.com/org/project",
	})
	text := "refactor(gitview): clean up diff view layout and panel resizing\n\nKeep the existing behavior while avoiding redundant recomputations across panes."
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		links := FindLinks(text, rules)
		if len(links) != 0 {
			b.Fatalf("links=%d", len(links))
		}
	}
}

func BenchmarkParseRemoteURL(b *testing.B) {
	urls := []string{
		"https://github.com/nsgo-dev/nsgo-onegit.git",
		"git@github.com:nsgo-dev/nsgo-onegit.git",
		"ssh://git@gitlab.com/org/sub/project.git",
		"https://dev.azure.com/myorg/myproj/_git/myrepo",
		"https://bitbucket.org/team/service.git",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, u := range urls {
			ref, ok := ParseRemoteURL(u)
			if !ok || ref.WebURL == "" {
				b.Fatalf("failed to parse %q", u)
			}
		}
	}
}

func BenchmarkParseGitHubPRList_100(b *testing.B) {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i := 0; i < 100; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		fmt.Fprintf(&buf, `{"number":%d,"title":"feat(pkg%d): improve performance","author":{"login":"dev%d","name":"Dev %d"},"state":"OPEN","headRefName":"feat/branch-%d","baseRefName":"main","url":"https://github.com/org/repo/pull/%d","updatedAt":"2026-06-01T12:00:00Z","isDraft":false,"reviewDecision":"APPROVED","statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS","state":"SUCCESS"},{"status":"COMPLETED","conclusion":"SUCCESS","state":"SUCCESS"}]}`,
			i+1, i%10, i%7, i%7, i, i+1)
	}
	buf.WriteByte(']')
	data := buf.Bytes()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		prs, err := parseGitHubPRList(data)
		if err != nil || len(prs) != 100 {
			b.Fatalf("prs=%d err=%v", len(prs), err)
		}
	}
}

func BenchmarkParseGitLabMRList_100(b *testing.B) {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i := 0; i < 100; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		fmt.Fprintf(&buf, `{"iid":%d,"title":"feat(pkg%d): improve performance","author":{"username":"dev%d","name":"Dev %d"},"state":"opened","source_branch":"feat/branch-%d","target_branch":"main","web_url":"https://gitlab.com/org/repo/-/merge_requests/%d","updated_at":"2026-06-01T12:00:00Z","draft":false,"work_in_progress":false,"approved":true,"detailed_merge_status":"mergeable","head_pipeline":{"status":"success"}}`,
			i+1, i%10, i%7, i%7, i, i+1)
	}
	buf.WriteByte(']')
	data := buf.Bytes()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mrs, err := parseGitLabMRList(data)
		if err != nil || len(mrs) != 100 {
			b.Fatalf("mrs=%d err=%v", len(mrs), err)
		}
	}
}

func TestFindLinksFastPathMatchesRegexp(t *testing.T) {
	rules := []IssueRule{
		{Pattern: `\B#(\d+)\b`, URLTemplate: "https://gitlab.com/org/proj/-/issues/$1"},
		{Pattern: `\B!(\d+)\b`, URLTemplate: "https://gitlab.com/org/proj/-/merge_requests/$1"},
	}
	reHash := regexp.MustCompile(`\B#(\d+)\b`)
	reBang := regexp.MustCompile(`\B!(\d+)\b`)
	inputs := []string{
		"",
		"no refs at all",
		"#1",
		"!2",
		"#123 !456",
		"foo#12 #34bar #56_ _#78 (#90) [!12]",
		"中文#42中文 和 !99!",
		"##12 !!34 #!56 !#78",
		"#abc !def #12a !34z #0",
		"Fixes #1234, relates to !567 and #42.",
	}
	for _, text := range inputs {
		got := FindLinks(text, rules)
		// Compute reference links directly with regexp.
		var want []TextLink
		for _, pair := range []struct {
			re   *regexp.Regexp
			tmpl string
		}{
			{reHash, rules[0].URLTemplate},
			{reBang, rules[1].URLTemplate},
		} {
			for _, m := range pair.re.FindAllStringSubmatchIndex(text, -1) {
				want = append(want, TextLink{
					Start: m[0],
					End:   m[1],
					Label: text[m[0]:m[1]],
					URL:   string(pair.re.ExpandString(nil, pair.tmpl, text, m)),
				})
			}
		}
		// Sort want by Start (no overlaps possible between # and !).
		for i := 0; i < len(want); i++ {
			for j := i + 1; j < len(want); j++ {
				if want[j].Start < want[i].Start {
					want[i], want[j] = want[j], want[i]
				}
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("FindLinks(%q) =\n  %+v\nwant:\n  %+v", text, got, want)
		}
	}
}

func TestRequiredRegexLiteralParity(t *testing.T) {
	rules := []IssueRule{
		{Pattern: `\b(PROJ-\d+)\b`, URLTemplate: "https://jira.example.com/browse/$1"},
		{Pattern: `(?i)\b(ticket-\d+)\b`, URLTemplate: "https://jira.example.com/browse/$1"},
		{Pattern: `\b(FOO|BAR)-(\d+)\b`, URLTemplate: "https://jira.example.com/browse/$1-$2"},
		{Pattern: `(?:GH-)?#(\d+)\b`, URLTemplate: "https://github.com/org/repo/issues/$1"},
		{Pattern: `((?:ABC)+)-(\d+)`, URLTemplate: "https://jira.example.com/browse/$1-$2"},
	}
	compiled := make([]*regexp.Regexp, len(rules))
	for i, r := range rules {
		compiled[i] = regexp.MustCompile(r.Pattern)
	}
	inputs := []string{
		"",
		"plain commit without issue ids",
		"Fixes PROJ-123 and TICKET-456",
		"See BAR-99, FOO-1, GH-#77, #88, ABCABC-5",
		"lowercase proj-123 should not match case-sensitive PROJ",
		"partial PROJ- and ABC- without digits",
	}
	for _, text := range inputs {
		for i, r := range rules {
			got := FindLinks(text, []IssueRule{r})
			var want []TextLink
			for _, m := range compiled[i].FindAllStringSubmatchIndex(text, -1) {
				want = append(want, TextLink{
					Start: m[0],
					End:   m[1],
					Label: text[m[0]:m[1]],
					URL:   string(compiled[i].ExpandString(nil, r.URLTemplate, text, m)),
				})
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("rule %q on %q:\ngot  %+v\nwant %+v", r.Pattern, text, got, want)
			}
		}
	}
}
