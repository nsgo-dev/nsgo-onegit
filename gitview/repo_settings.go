package gitview

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/nsgo-onegit/gitview/hosting"
)

// opRepoConfig is the Git write updating repository-local config.
const opRepoConfig = "repo-config"

// UserConfig holds repository-local and effective Git user identity values.
type UserConfig struct {
	LocalName      string
	LocalEmail     string
	EffectiveName  string
	EffectiveEmail string
}

// LocalUserConfig reads local and effective user.name and user.email for path.
func (g Git) LocalUserConfig(path string) (UserConfig, error) {
	var cfg UserConfig
	cfg.LocalName, _ = g.Run(path, "config", "--local", "--get", "user.name")
	cfg.LocalEmail, _ = g.Run(path, "config", "--local", "--get", "user.email")
	cfg.EffectiveName, _ = g.Run(path, "config", "--get", "user.name")
	cfg.EffectiveEmail, _ = g.Run(path, "config", "--get", "user.email")
	return cfg, nil
}

// SetLocalUserConfig sets or unsets repository-local user.name and user.email.
func (g Git) SetLocalUserConfig(path, name, email string) error {
	setOrUnset := func(key, value string) error {
		value = strings.TrimSpace(value)
		if value != "" {
			_, err := g.Run(path, "config", "--local", key, value)
			return err
		}
		// Only unset when currently configured locally, avoiding exit code 5.
		if cur, err := g.Run(path, "config", "--local", "--get", key); err == nil && cur != "" {
			_, err = g.Run(path, "config", "--local", "--unset", key)
			return err
		}
		return nil
	}
	if err := setOrUnset("user.name", name); err != nil {
		return err
	}
	return setOrUnset("user.email", email)
}

// ensureHostingCache resolves and caches the repository's default hosting repo
// and built-in issue rules, refreshing automatically if remoteURLs or
// tracking.Upstream changed.
func (v *View) ensureHostingCache() {
	r := &v.repo
	if r.hostingCached && r.hostingUpstream == v.tracking.Upstream && r.hostingRemoteCnt == len(r.remoteURLs) &&
		(r.hostingRemoteName == "" || r.remoteURLs[r.hostingRemoteName] == r.hostingRemoteURL) {
		return
	}
	remote := refRemote(r.github, v.tracking.Upstream)
	if remote == "" {
		if _, ok := r.remoteURLs["origin"]; ok {
			remote = "origin"
		} else if len(r.remoteURLs) == 1 {
			for name := range r.remoteURLs {
				remote = name
			}
		}
	}
	rawURL := r.remoteURLs[remote]
	r.hostingCached = true
	r.hostingUpstream = v.tracking.Upstream
	r.hostingRemoteCnt = len(r.remoteURLs)
	r.hostingRemoteName = remote
	r.hostingRemoteURL = rawURL
	if rawURL == "" {
		r.hostingRepo = hosting.RepoRef{}
		r.hostingRepoOK = false
		r.hostingRules = nil
		return
	}
	repo, ok := hosting.ParseRemoteURL(rawURL)
	r.hostingRepo = repo
	r.hostingRepoOK = ok
	if ok {
		r.hostingRules = hosting.DefaultIssueRules(repo)
	} else {
		r.hostingRules = nil
	}
}

// defaultHostingRepo parses the tracked or default remote URL into a hosting.RepoRef.
func (v *View) defaultHostingRepo() (hosting.RepoRef, bool) {
	v.ensureHostingCache()
	return v.repo.hostingRepo, v.repo.hostingRepoOK
}

// effectiveIssueRules returns the repository's configured issue tracker rules,
// falling back to hosting.DefaultIssueRules when no custom rules are stored.
func (v *View) effectiveIssueRules() []hosting.IssueRule {
	root := v.pinnedRoot()
	if root != "" && v.state.IssueRules != nil {
		if rules, ok := v.state.IssueRules[root]; ok {
			return rules
		}
	}
	v.ensureHostingCache()
	return v.repo.hostingRules
}

// openURL opens rawURL through Options.OpenURL when provided, else Scope.OpenURL.
func (v *View) openURL(cx *core.Scope, rawURL string) {
	if rawURL == "" {
		return
	}
	if v.opts.OpenURL != nil {
		v.opts.OpenURL(rawURL)
		return
	}
	if cx != nil {
		cx.OpenURL(rawURL, nil)
		return
	}
	if v.opts.OpenFile != nil {
		go func() { _ = v.opts.OpenFile(rawURL) }()
	}
}
