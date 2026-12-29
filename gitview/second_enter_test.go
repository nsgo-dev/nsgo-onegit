package gitview

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-onegit/gitview/hosting"
)

// A second Enter on a removal button must not reach the row that takes the
// removed one's place.
func TestSecondEnterRemovesOneIssueRule(t *testing.T) {
	repo := testRepo(t)
	v, app, wait := startView(t, Options{Language: "en"})
	v.SetPath(repo)
	wait(func() bool { return !v.Loading() && v.repo.loaded })
	rule := hosting.IssueRule{Pattern: `#(\d+)`, URLTemplate: "https://example.com/$1"}
	other := hosting.IssueRule{Pattern: `X-(\d+)`, URLTemplate: "https://example.com/x/$1"}
	v.state.IssueRules = map[string][]hosting.IssueRule{v.pinnedRoot(): {rule, rule, other}}
	v.openRepoSettings()
	wait(func() bool { return !v.repoSettings.loading })

	app.Focus("id:issue-rule-delete-0")
	app.Key("Enter")
	app.Key("Enter")
	if n := len(v.repoSettings.rules); n != 2 {
		t.Fatalf("%d rules after two Enters, want 2", n)
	}
	app.Press("id:repo-settings-dialog >> id:confirm")
	if got := v.state.IssueRules[v.pinnedRoot()]; !slices.Equal(got, []hosting.IssueRule{rule, other}) {
		t.Fatalf("saved rules = %+v", got)
	}
}
