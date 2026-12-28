package hosting

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const maxCompiledIssueRegexps = 256

var issueRegexpCache = struct {
	mu sync.RWMutex
	m  map[string]*regexp.Regexp
}{
	m: make(map[string]*regexp.Regexp, 16),
}

func compileIssuePattern(pattern string) (*regexp.Regexp, error) {
	issueRegexpCache.mu.RLock()
	re, ok := issueRegexpCache.m[pattern]
	issueRegexpCache.mu.RUnlock()
	if ok {
		return re, nil
	}
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	issueRegexpCache.mu.Lock()
	if len(issueRegexpCache.m) >= maxCompiledIssueRegexps {
		clear(issueRegexpCache.m)
	}
	issueRegexpCache.m[pattern] = compiled
	issueRegexpCache.mu.Unlock()
	return compiled, nil
}

// IssueRule matches issue or ticket identifiers in commit messages and expands
// them into clickable web URLs, matching Fork's Repository Settings rules.
// Pattern is a Go regular expression (RE2) and URLTemplate supports capture
// group references such as $1, $2, or ${name}.
type IssueRule struct {
	Pattern     string `yaml:"pattern" json:"pattern"`
	URLTemplate string `yaml:"url_template" json:"urlTemplate"`
}

// TextLink is a matched clickable issue link located at byte range [Start, End)
// in the original text.
type TextLink struct {
	Start int
	End   int
	Label string
	URL   string
}

// ValidateIssueRule verifies that rule has a non-empty valid regular expression
// and a non-empty HTTP(S) URL template.
func ValidateIssueRule(rule IssueRule) error {
	pattern := strings.TrimSpace(rule.Pattern)
	if pattern == "" {
		return errors.New("issue rule pattern is empty")
	}
	if _, err := compileIssuePattern(pattern); err != nil {
		return fmt.Errorf("invalid issue rule pattern: %w", err)
	}
	tmpl := strings.TrimSpace(rule.URLTemplate)
	if tmpl == "" {
		return errors.New("issue rule URL template is empty")
	}
	lower := strings.ToLower(tmpl)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return errors.New("issue rule URL template must start with http:// or https://")
	}
	return nil
}

// DefaultIssueRules returns the built-in Fork-style issue tracker regex rules
// for repo's hosting provider, or nil when repo has no recognized provider.
func DefaultIssueRules(repo RepoRef) []IssueRule {
	if repo.WebURL == "" {
		return nil
	}
	switch repo.Provider {
	case ProviderGitHub:
		return []IssueRule{
			{Pattern: `\B#(\d+)\b`, URLTemplate: repo.WebURL + "/issues/$1"},
		}
	case ProviderGitLab:
		return []IssueRule{
			{Pattern: `\B#(\d+)\b`, URLTemplate: repo.WebURL + "/-/issues/$1"},
			{Pattern: `\B!(\d+)\b`, URLTemplate: repo.WebURL + "/-/merge_requests/$1"},
		}
	case ProviderBitbucket:
		return []IssueRule{
			{Pattern: `\B#(\d+)\b`, URLTemplate: repo.WebURL + "/issues/$1"},
		}
	case ProviderAzureDevOps:
		base := azureWorkItemsBaseURL(repo)
		if base == "" {
			return nil
		}
		return []IssueRule{
			{Pattern: `\B#(\d+)\b`, URLTemplate: base + "/edit/$1"},
		}
	default:
		return nil
	}
}

func azureWorkItemsBaseURL(repo RepoRef) string {
	// repo.WebURL is https://<host>/<owner>/_git/<name>; strip /_git/<name>.
	if prefix, _, ok := strings.Cut(repo.WebURL, "/_git/"); ok && prefix != "" {
		return prefix + "/_workitems"
	}
	return ""
}

type linkCandidate struct {
	link      TextLink
	ruleIndex int
}

func isASCIIWordByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '_'
}

// expandSimpleGroup1 expands a URL template that contains only a single "$1"
// capture reference (with no other '$' signs). Returns ("", false) for more
// complex templates so the caller falls back to regexp.ExpandString.
func splitSimpleGroup1Template(tmpl string) (prefix, suffix string, ok bool) {
	idx := strings.IndexByte(tmpl, '$')
	if idx < 0 {
		return tmpl, "", true
	}
	if idx+1 >= len(tmpl) || tmpl[idx+1] != '1' {
		return "", "", false
	}
	// Ensure "$1" is not part of "$10" and no other '$' appears in suffix.
	if idx+2 < len(tmpl) && isASCIIWordByte(tmpl[idx+2]) {
		return "", "", false
	}
	rest := tmpl[idx+2:]
	if strings.IndexByte(rest, '$') >= 0 {
		return "", "", false
	}
	return tmpl[:idx], rest, true
}

// appendPrefixNumberCandidates matches RE2 patterns `\B#(\d+)\b` and `\B!(\d+)\b`
// directly without invoking the regexp engine. In RE2, `\w` is strictly ASCII
// `[0-9A-Za-z_]`, so `\B` before non-word prefix holds iff start == 0 or
// !isASCIIWordByte(text[start-1]), and `\b` after digits holds iff end == len(text)
// or !isASCIIWordByte(text[end]).
func appendPrefixNumberCandidates(candidates []linkCandidate, text string, prefixByte byte, tmpl string, ruleIdx int) ([]linkCandidate, bool) {
	tPrefix, tSuffix, simple := splitSimpleGroup1Template(tmpl)
	if !simple {
		return candidates, false
	}
	hasGroup := strings.IndexByte(tmpl, '$') >= 0
	if !hasGroup && !isSafeHTTPURL(tmpl) {
		return candidates, true
	}
	// Quick pre-check: if prefixByte never appears in text, zero matches.
	pos := strings.IndexByte(text, prefixByte)
	if pos < 0 {
		return candidates, true
	}
	safeBase := hasGroup && isSafeHTTPURL(tPrefix+"0"+tSuffix)
	for pos >= 0 {
		if pos == 0 || !isASCIIWordByte(text[pos-1]) {
			j := pos + 1
			for j < len(text) && text[j] >= '0' && text[j] <= '9' {
				j++
			}
			if j > pos+1 && (j == len(text) || !isASCIIWordByte(text[j])) {
				var expanded string
				if hasGroup {
					expanded = tPrefix + text[pos+1:j] + tSuffix
				} else {
					expanded = tmpl
				}
				if safeBase || isSafeHTTPURL(expanded) {
					candidates = append(candidates, linkCandidate{
						link: TextLink{
							Start: pos,
							End:   j,
							Label: text[pos:j],
							URL:   expanded,
						},
						ruleIndex: ruleIdx,
					})
				}
				pos = j
				if pos >= len(text) {
					break
				}
				next := strings.IndexByte(text[pos:], prefixByte)
				if next < 0 {
					break
				}
				pos += next
				continue
			}
		}
		pos++
		if pos >= len(text) {
			break
		}
		next := strings.IndexByte(text[pos:], prefixByte)
		if next < 0 {
			break
		}
		pos += next
	}
	return candidates, true
}

// FindLinks scans text against rules and returns sorted, non-overlapping byte
// spans for clickable issue links. Invalid regular expressions, empty patterns,
// empty matches, and non-HTTP(S) expanded URLs are safely ignored.
//
// When two matches overlap, the earlier starting span wins; ties at the same
// start offset favor the earlier rule in rules, then the longer match.
func FindLinks(text string, rules []IssueRule) []TextLink {
	if text == "" || len(rules) == 0 {
		return nil
	}

	var candidates []linkCandidate
	var expandBuf []byte
	for ruleIdx, rule := range rules {
		if strings.TrimSpace(rule.Pattern) == "" || strings.TrimSpace(rule.URLTemplate) == "" {
			continue
		}
		switch rule.Pattern {
		case `\B#(\d+)\b`:
			var handled bool
			candidates, handled = appendPrefixNumberCandidates(candidates, text, '#', rule.URLTemplate, ruleIdx)
			if handled {
				continue
			}
		case `\B!(\d+)\b`:
			var handled bool
			candidates, handled = appendPrefixNumberCandidates(candidates, text, '!', rule.URLTemplate, ruleIdx)
			if handled {
				continue
			}
		}
		re, err := compileIssuePattern(rule.Pattern)
		if err != nil {
			continue
		}
		matches := re.FindAllStringSubmatchIndex(text, -1)
		for _, m := range matches {
			if len(m) < 2 {
				continue
			}
			start, end := m[0], m[1]
			if start < 0 || end <= start {
				continue
			}
			expandBuf = re.ExpandString(expandBuf[:0], rule.URLTemplate, text, m)
			expanded := string(expandBuf)
			if !isSafeHTTPURL(expanded) {
				continue
			}
			candidates = append(candidates, linkCandidate{
				link: TextLink{
					Start: start,
					End:   end,
					Label: text[start:end],
					URL:   expanded,
				},
				ruleIndex: ruleIdx,
			})
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	if len(candidates) > 1 {
		slices.SortFunc(candidates, func(a, b linkCandidate) int {
			if a.link.Start != b.link.Start {
				if a.link.Start < b.link.Start {
					return -1
				}
				return 1
			}
			if a.ruleIndex != b.ruleIndex {
				if a.ruleIndex < b.ruleIndex {
					return -1
				}
				return 1
			}
			if a.link.End != b.link.End {
				if a.link.End > b.link.End {
					return -1
				}
				return 1
			}
			return 0
		})
	}

	result := make([]TextLink, 0, len(candidates))
	lastEnd := 0
	for _, c := range candidates {
		if c.link.Start < lastEnd {
			continue
		}
		result = append(result, c.link)
		lastEnd = c.link.End
	}
	return result
}

func isSafeHTTPURL(raw string) bool {
	// Fast path for standard ASCII http(s)://host[/path] URLs without
	// allocating a *url.URL via url.Parse.
	var rest string
	switch {
	case strings.HasPrefix(raw, "https://"):
		rest = raw[8:]
	case strings.HasPrefix(raw, "http://"):
		rest = raw[7:]
	default:
		u, err := url.Parse(raw)
		if err != nil {
			return false
		}
		scheme := strings.ToLower(u.Scheme)
		return (scheme == "https" || scheme == "http") && u.Host != ""
	}
	if len(rest) == 0 {
		return false
	}
	// Validate host up to first '/', '?', '#' or end.
	hostEnd := len(rest)
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c == '/' || c == '?' || c == '#' {
			hostEnd = i
			break
		}
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_') {
			goto slow
		}
	}
	if hostEnd == 0 {
		return false
	}
	// Validate remaining URL characters have no control chars, whitespace, or '%' escapes.
	for i := hostEnd; i < len(rest); i++ {
		c := rest[i]
		if c <= 0x20 || c >= 0x7f || c == '%' {
			goto slow
		}
	}
	return true
slow:
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "https" || scheme == "http") && u.Host != ""
}
