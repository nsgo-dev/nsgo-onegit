package gitview

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-onegit/gitview/host"
)

var (
	gitBufPool = sync.Pool{
		New: func() any { return new(bytes.Buffer) },
	}
	gitBuilderPool = sync.Pool{
		New: func() any { return new(strings.Builder) },
	}
	gitStringSlicePool = sync.Pool{
		New: func() any { s := make([]string, 0, 128); return &s },
	}
)

const maxPooledGitBufCap = 2 << 20

func getGitBuf() *bytes.Buffer {
	b := gitBufPool.Get().(*bytes.Buffer)
	b.Reset()
	return b
}

func putGitBuf(b *bytes.Buffer) {
	if b.Cap() <= maxPooledGitBufCap {
		b.Reset()
		gitBufPool.Put(b)
	}
}

// Timeouts bound local reads, full history reads and commands that may reach
// a remote.
const (
	readTimeout    = 60 * time.Second
	historyTimeout = 5 * time.Minute
	networkTimeout = 5 * time.Minute
)

// ErrDetached is a push that names no local branch.
var ErrDetached = errors.New("no branch is checked out")

// ErrNothingToStash is a stash of a worktree without changes to save.
var ErrNothingToStash = errors.New("no local changes to save")

// ErrNoRemote is a push that names no remote to send the branch to.
var ErrNoRemote = errors.New("no remote to push the branch to")

// ErrNoGitHubCLI is a GitHub repository creation without the GitHub CLI to
// run it.
var ErrNoGitHubCLI = errors.New("the GitHub CLI (gh) is not installed")

// ErrNotMerged is a deletion of one of UnmergedBranches without force.
var ErrNotMerged = errors.New("the branch has commits its upstream, or the checked out branch, lacks")

// ErrNotFastForward is a fast-forward of a branch with commits its target
// lacks.
var ErrNotFastForward = errors.New("the branch has diverged and cannot fast-forward")

// Git runs git on Host, or on the local machine when Host is nil, where
// the paths it takes and returns are.
type Git struct {
	Host host.Host
	// env is added to every command's environment.
	env       []string
	ctx       context.Context
	onCommand func(args []string, stdout, stderr string, err error)
}

// withActivity returns a copy of g whose commands inherit ctx and report
// each command invocation and output to onCommand.
func (g Git) withActivity(ctx context.Context, onCommand func(args []string, stdout, stderr string, err error)) Git {
	g.ctx = ctx
	g.onCommand = onCommand
	return g
}

// localHost runs a Git without a Host; tests keep the process's GIT_*
// configuration in it.
var localHost host.Host = &host.Local{}

// host returns where g runs.
func (g Git) host() host.Host {
	if g.Host == nil {
		return localHost
	}
	return g.Host
}

// context returns the context g's commands and file accesses inherit.
func (g Git) context() context.Context {
	if g.ctx == nil {
		return context.Background()
	}
	return g.ctx
}

// os returns the host's operating system, which decides its path syntax.
func (g Git) os() string { return g.host().OS() }

// join joins a host path with a slash-separated path relative to it.
func (g Git) join(dir, rel string) string {
	goos := g.os()
	return host.Join(goos, dir, host.FromSlash(goos, rel))
}

// file runs fn on the host's files with a timeout.
func file[T any](g Git, fn func(ctx context.Context, h host.Host) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(g.context(), readTimeout)
	defer cancel()
	return fn(ctx, g.host())
}

func (g Git) readFile(name string) ([]byte, error) {
	return file(g, func(ctx context.Context, h host.Host) ([]byte, error) { return h.ReadFile(ctx, name) })
}

func (g Git) writeFile(name string, data []byte, perm fs.FileMode) error {
	_, err := file(g, func(ctx context.Context, h host.Host) (struct{}, error) {
		return struct{}{}, h.WriteFile(ctx, name, data, perm)
	})
	return err
}

func (g Git) mkdirAll(name string) error {
	_, err := file(g, func(ctx context.Context, h host.Host) (struct{}, error) {
		return struct{}{}, h.MkdirAll(ctx, name, 0o755)
	})
	return err
}

func (g Git) stat(name string) (host.FileInfo, error) {
	return file(g, func(ctx context.Context, h host.Host) (host.FileInfo, error) { return h.Stat(ctx, name) })
}

func (g Git) lstat(name string) (host.FileInfo, error) {
	return file(g, func(ctx context.Context, h host.Host) (host.FileInfo, error) { return h.Lstat(ctx, name) })
}

// removeAll removes name from the host, even after g's context ends.
func (g Git) removeAll(name string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(g.context()), readTimeout)
	defer cancel()
	g.host().RemoveAll(ctx, name)
}

// exists reports whether name is on the host, without following a symbolic
// link.
func (g Git) exists(name string) bool {
	_, err := g.lstat(name)
	return err == nil
}

// Run runs git in dir and returns its trimmed standard output, or its
// standard error as the error.
func (g Git) Run(dir string, args ...string) (string, error) {
	return g.runFor(readTimeout, dir, args...)
}

func (g Git) runFor(timeout time.Duration, dir string, args ...string) (string, error) {
	out, err := g.outputString(timeout, dir, args...)
	return strings.TrimSpace(out), err
}

// output runs git and returns its standard output untrimmed.
func (g Git) output(timeout time.Duration, dir string, args ...string) ([]byte, error) {
	return g.outputWith(timeout, dir, nil, args...)
}

// outputString runs git and returns its standard output untrimmed as a string,
// streaming directly into a strings.Builder to avoid copying []byte to string.
func (g Git) outputString(timeout time.Duration, dir string, args ...string) (string, error) {
	return g.programString(timeout, "git", dir, nil, nil, args...)
}

// outputWith runs git with input as its standard input, unless it is nil.
func (g Git) outputWith(timeout time.Duration, dir string, input []byte, args ...string) ([]byte, error) {
	return g.program(timeout, "git", dir, input, nil, args...)
}

func (g Git) mergedEnv(env []string) []string {
	if len(env) == 0 {
		return g.env
	}
	if len(g.env) == 0 {
		return env
	}
	return append(slices.Clone(g.env), env...)
}

// outputBuf runs git and returns its standard output backed by a pooled buffer.
// Callers must invoke release once finished reading the returned slice and must
// not retain references into it after release.
func (g Git) outputBuf(timeout time.Duration, dir string, args ...string) ([]byte, func(), error) {
	ctx, cancel := context.WithTimeout(g.context(), timeout)
	defer cancel()
	stdout := getGitBuf()
	stderr := getGitBuf()
	defer putGitBuf(stderr)
	err := host.Run(ctx, g.host(), host.Command{Name: "git", Args: args, Dir: dir,
		Env: g.mergedEnv(nil), Stdout: stdout, Stderr: stderr})
	if g.onCommand != nil {
		g.onCommand(args, stdout.String(), stderr.String(), err)
	}
	if err != nil {
		putGitBuf(stdout)
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, nil, errors.New(msg)
		}
		return nil, nil, err
	}
	return stdout.Bytes(), func() { putGitBuf(stdout) }, nil
}

// program runs name with env added to g's environment.
func (g Git) program(timeout time.Duration, name, dir string, input []byte, env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(g.context(), timeout)
	defer cancel()
	var stdout bytes.Buffer
	stderr := getGitBuf()
	defer putGitBuf(stderr)
	err := host.Run(ctx, g.host(), host.Command{Name: name, Args: args, Dir: dir,
		Env: g.mergedEnv(env), Stdin: input, Stdout: &stdout, Stderr: stderr})
	if g.onCommand != nil && name == "git" {
		g.onCommand(args, stdout.String(), stderr.String(), err)
	}
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// programString runs name with env added to g's environment, returning stdout
// via a pooled strings.Builder so large Git outputs avoid a full []byte-to-string copy.
func (g Git) programString(timeout time.Duration, name, dir string, input []byte, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(g.context(), timeout)
	defer cancel()
	stdout := gitBuilderPool.Get().(*strings.Builder)
	stdout.Reset()
	stderr := getGitBuf()
	defer putGitBuf(stderr)
	err := host.Run(ctx, g.host(), host.Command{Name: name, Args: args, Dir: dir,
		Env: g.mergedEnv(env), Stdin: input, Stdout: stdout, Stderr: stderr})
	out := stdout.String()
	stdout.Reset()
	gitBuilderPool.Put(stdout)
	if g.onCommand != nil && name == "git" {
		g.onCommand(args, out, stderr.String(), err)
	}
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return out, nil
}

func (g Git) withEnv(values ...string) Git {
	g.env = append(slices.Clone(g.env), values...)
	return g
}

// network runs a command that may reach a remote. It never prompts, so a
// missing credential fails instead of hanging.
func (g Git) network(path string, args ...string) error {
	_, err := g.withEnv("GIT_TERMINAL_PROMPT=0").runFor(networkTimeout, path, args...)
	return err
}

// Top returns the top of the worktree containing path, failing outside a
// repository.
func (g Git) Top(path string) (string, error) {
	return g.Run(path, "rev-parse", "--show-toplevel")
}

// Unborn reports whether the worktree at path has no commit checked out yet.
func (g Git) Unborn(path string) bool {
	_, err := g.Run(path, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	return err != nil
}

// Commit is one revision of a repository's history.
type Commit struct {
	Hash, Short string
	// Parents lists the parent hashes, the first parent first.
	Parents []string
	// Refs are the branches, remote branches and tags pointing at the
	// commit, as git log decorates it: "HEAD -> main", "origin/main" or
	// "tag: v1".
	Refs                      []string
	Author, AuthorEmail       string
	Committer, CommitterEmail string
	AuthorDate, CommitDate    time.Time
	// CoAuthors are the people the message's Co-authored-by trailers name,
	// in order, without repeats.
	CoAuthors     []Person
	Subject, Body string
}

// Person is a name and an email address, either of which may be empty.
type Person struct {
	Name, Email string
}

// Commits reads the history of the repository containing path, newest first
// with each commit after its children so a revision graph can follow it. It
// covers every branch, remote branch and tag, and the checked out commit. A
// repository without commits has an empty history.
func (g Git) Commits(path string) ([]Commit, error) {
	return g.CommitsForRefs(path, nil)
}

// CommitsForRefs reads the history reachable from refSpecs, or every branch,
// remote branch, tag and HEAD when refSpecs is empty.
func (g Git) CommitsForRefs(path string, refSpecs []string) ([]Commit, error) {
	args := []string{"--no-optional-locks", "log", "--date-order", "-z",
		"--decorate-refs=refs/heads", "--decorate-refs=refs/remotes", "--decorate-refs=refs/tags", "--decorate-refs=HEAD",
		"--pretty=format:%H%x1f%h%x1f%P%x1f%D%x1f%an%x1f%ae%x1f%aI%x1f%cn%x1f%ce%x1f%cI%x1f%(trailers:key=Co-authored-by,valueonly,unfold,separator=%x1e)%x1f%s%x1f%b"}
	if len(refSpecs) > 0 {
		args = append(args, refSpecs...)
	} else {
		args = append(args, "--branches", "--remotes", "--tags")
		if !g.Unborn(path) {
			args = append(args, "HEAD")
		} else if refs, _ := g.Run(path, "for-each-ref", "--count=1", "refs/heads", "refs/remotes", "refs/tags"); refs == "" {
			return nil, nil
		}
	}
	out, err := g.outputString(historyTimeout, path, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	return parseCommits(out), nil
}

// HeadAncestors lists HEAD and every commit reachable from HEAD.
func (g Git) HeadAncestors(path string) (map[string]bool, error) {
	s, err := g.outputString(historyTimeout, path, "--no-optional-locks", "rev-list", "HEAD")
	if err != nil {
		return nil, err
	}
	ancestors := make(map[string]bool, strings.Count(s, "\n")+1)
	for len(s) > 0 {
		var line string
		if idx := strings.IndexByte(s, '\n'); idx >= 0 {
			line, s = s[:idx], s[idx+1:]
		} else {
			line, s = s, ""
		}
		line = strings.TrimSpace(line)
		if line != "" {
			ancestors[line] = true
		}
	}
	return ancestors, nil
}

// parseRFC3339 parses an RFC3339 timestamp using stdlib time.Time.UnmarshalText
// via a stack buffer, avoiding layout token parsing and heap allocations.
func parseRFC3339(s string) (time.Time, error) {
	var t time.Time
	var buf [40]byte
	if len(s) <= len(buf) {
		n := copy(buf[:], s)
		if err := t.UnmarshalText(buf[:n]); err == nil {
			return t, nil
		}
	}
	return time.Parse(time.RFC3339, s)
}

func parseCommits(out string) []Commit {
	if out == "" {
		return nil
	}
	est := strings.Count(out, "\x00")
	if out[len(out)-1] != 0 {
		est++
	}
	commits := make([]Commit, 0, est)
	parentSlab := make([]string, 0, est+est/8)
	refSlab := make([]string, 0, max(16, est/4))
	coAuthorSlab := make([]Person, 0, max(16, est/4))
	for len(out) > 0 {
		var record string
		if idx := strings.IndexByte(out, 0); idx >= 0 {
			record, out = out[:idx], out[idx+1:]
		} else {
			record, out = out, ""
		}
		for len(record) > 0 && record[0] == '\n' {
			record = record[1:]
		}
		if record == "" {
			continue
		}
		var fields [12]string
		ok := true
		for i := range fields {
			sep := strings.IndexByte(record, '\x1f')
			if sep < 0 {
				ok = false
				break
			}
			fields[i] = record[:sep]
			record = record[sep+1:]
		}
		if !ok || fields[0] == "" {
			continue
		}
		authored, _ := parseRFC3339(fields[6])
		committed := authored
		if fields[9] != fields[6] {
			committed, _ = parseRFC3339(fields[9])
		}
		var parents []string
		if p := fields[2]; p != "" {
			start := len(parentSlab)
			if strings.IndexByte(p, ' ') < 0 && strings.IndexByte(p, '\t') < 0 {
				parentSlab = append(parentSlab, p)
				parents = parentSlab[start : start+1 : start+1]
			} else {
				for len(p) > 0 {
					for len(p) > 0 && (p[0] == ' ' || p[0] == '\t') {
						p = p[1:]
					}
					if p == "" {
						break
					}
					end := 0
					for end < len(p) && p[end] != ' ' && p[end] != '\t' {
						end++
					}
					parentSlab = append(parentSlab, p[:end])
					p = p[end:]
				}
				if len(parentSlab) > start {
					parents = parentSlab[start:len(parentSlab):len(parentSlab)]
				}
			}
		}
		var refs []string
		if r := fields[3]; r != "" {
			start := len(refSlab)
			for {
				ref, rest, hasMore := strings.Cut(r, ", ")
				if ref != "" {
					refSlab = append(refSlab, ref)
				}
				if !hasMore {
					break
				}
				r = rest
			}
			if len(refSlab) > start {
				refs = refSlab[start:len(refSlab):len(refSlab)]
			}
		}
		var coAuthors []Person
		if fields[10] != "" {
			start := len(coAuthorSlab)
			coAuthorSlab = appendCoAuthors(coAuthorSlab, fields[10])
			if len(coAuthorSlab) > start {
				coAuthors = coAuthorSlab[start:len(coAuthorSlab):len(coAuthorSlab)]
			}
		}
		body := ""
		if record != "" {
			body = strings.TrimSpace(record)
		}
		commits = append(commits, Commit{
			Hash: fields[0], Short: fields[1], Parents: parents, Refs: refs,
			Author: fields[4], AuthorEmail: fields[5], AuthorDate: authored,
			Committer: fields[7], CommitterEmail: fields[8], CommitDate: committed,
			CoAuthors: coAuthors,
			Subject:   fields[11], Body: body,
		})
	}
	return commits
}

// appendCoAuthors appends trailer values such as "Name <email>", separated by
// U+001E, into dst, skipping repeated addresses within the commit.
func appendCoAuthors(dst []Person, values string) []Person {
	if values == "" {
		return dst
	}
	start := len(dst)
	rem := values
	for {
		var value string
		var hasMore bool
		value, rem, hasMore = strings.Cut(rem, "\x1e")
		var p Person
		value = strings.TrimSpace(value)
		if name, rest, ok := strings.Cut(value, "<"); ok {
			p = Person{Name: strings.TrimSpace(name), Email: strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), ">"))}
		} else if strings.IndexByte(value, '@') >= 0 {
			p.Email = value
		} else {
			p.Name = value
		}
		if p != (Person{}) {
			dup := false
			for i := start; i < len(dst); i++ {
				o := dst[i]
				if strings.EqualFold(o.Email, p.Email) && (p.Email != "" || o.Name == p.Name) {
					dup = true
					break
				}
			}
			if !dup {
				dst = append(dst, p)
			}
		}
		if !hasMore {
			break
		}
	}
	return dst
}

// parseCoAuthors reads trailer values such as "Name <email>", separated by
// U+001E, skipping repeated addresses.
func parseCoAuthors(values string) []Person {
	return appendCoAuthors(nil, values)
}

// Ref is a branch, remote branch or tag and the commit it points at. A
// local branch also names the branch of a remote it tracks while that
// exists, with the commits it has that the upstream lacks, Ahead, and those
// the upstream has that it lacks, Behind.
type Ref struct {
	Name, Hash    string
	Upstream      RemoteBranch
	Ahead, Behind int
	Date          time.Time
}

// Refs are a repository's local branches, remote branches and tags, each
// sorted by name.
type Refs struct {
	Branches, Remotes, Tags []Ref
}

// Refs reads the branches, remote branches and tags of the repository
// containing path. A tag names the commit it points at, peeled through an
// annotated tag; a remote's HEAD alias is left out.
func (g Git) Refs(path string) (Refs, error) {
	raw, err := g.outputString(readTimeout, path, "for-each-ref",
		"--format=%(refname)%00%(objectname)%00%(*objectname)%00%(upstream:remotename)%00%(upstream:remoteref)%00%(upstream:track)%00%(creatordate:unix)",
		"refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return Refs{}, err
	}
	out := strings.TrimSpace(raw)
	if out == "" {
		return Refs{}, nil
	}
	est := strings.Count(out, "\n") + 1
	capEach := max(8, est/3+8)
	refs := Refs{
		Branches: make([]Ref, 0, capEach),
		Remotes:  make([]Ref, 0, capEach),
		Tags:     make([]Ref, 0, capEach),
	}
	for len(out) > 0 {
		var line string
		if idx := strings.IndexByte(out, '\n'); idx >= 0 {
			line, out = out[:idx], out[idx+1:]
		} else {
			line, out = out, ""
		}
		f0, rest, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		f1, rest, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		f2, rest, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		f3, rest, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		f4, rest, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		f5, f6, hasDate := strings.Cut(rest, "\x00")
		ref := Ref{Hash: f1}
		if f2 != "" {
			ref.Hash = f2
		}
		if hasDate {
			if tsStr := strings.TrimSpace(f6); tsStr != "" {
				if ts, err := strconv.ParseInt(tsStr, 10, 64); err == nil && ts > 0 {
					ref.Date = time.Unix(ts, 0)
				}
			}
		}
		switch {
		case strings.HasPrefix(f0, "refs/heads/"):
			ref.Name = f0[len("refs/heads/"):]
			if branch, ok := strings.CutPrefix(f4, "refs/heads/"); ok && f3 != "" && f3 != "." && f5 != "[gone]" {
				ref.Upstream = RemoteBranch{f3, branch}
				if f5 != "" {
					ref.Ahead, ref.Behind = trackCounts(f5)
				}
			}
			refs.Branches = append(refs.Branches, ref)
		case strings.HasPrefix(f0, "refs/remotes/"):
			name := f0[len("refs/remotes/"):]
			if !strings.HasSuffix(name, "/HEAD") {
				ref.Name = name
				refs.Remotes = append(refs.Remotes, ref)
			}
		case strings.HasPrefix(f0, "refs/tags/"):
			ref.Name = f0[len("refs/tags/"):]
			refs.Tags = append(refs.Tags, ref)
		}
	}
	return refs, nil
}

// trackCounts reads the ahead and behind counts of a branch's
// %(upstream:track), such as "[ahead 1, behind 2]".
func trackCounts(track string) (ahead, behind int) {
	track = strings.Trim(track, "[]")
	if track == "" {
		return 0, 0
	}
	for {
		part, rest, more := strings.Cut(track, ", ")
		if n, ok := strings.CutPrefix(part, "ahead "); ok {
			ahead, _ = strconv.Atoi(n)
		} else if n, ok := strings.CutPrefix(part, "behind "); ok {
			behind, _ = strconv.Atoi(n)
		}
		if !more {
			break
		}
		track = rest
	}
	return ahead, behind
}

// RemoteURLs maps every remote of the repository containing path to its
// fetch URL.
func (g Git) RemoteURLs(path string) (map[string]string, error) {
	out, err := g.Run(path, "remote", "-v")
	if err != nil {
		return nil, err
	}
	remotes := map[string]string{}
	for line := range strings.Lines(out) {
		name, rest, _ := strings.Cut(strings.TrimSpace(line), "\t")
		url, kind, _ := strings.Cut(rest, " ")
		if kind == "(fetch)" {
			remotes[name] = url
		}
	}
	return remotes, nil
}

// GitHubRemotes maps every remote of the repository containing path to
// whether its fetch URL is on github.com, over HTTPS or SSH.
func (g Git) GitHubRemotes(path string) (map[string]bool, error) {
	urls, err := g.RemoteURLs(path)
	if err != nil {
		return nil, err
	}
	remotes := map[string]bool{}
	for name, url := range urls {
		remotes[name] = onGitHub(url)
	}
	return remotes, nil
}

// onGitHub reports whether a remote URL, such as https://github.com/o/r,
// git@github.com:o/r or ssh://git@github.com/o/r, is on github.com.
func onGitHub(url string) bool {
	if _, rest, ok := strings.Cut(url, "://"); ok {
		url = rest
	} else if !strings.Contains(url, ":") {
		// A path without a scheme or host is a local repository.
		return false
	}
	host, _, _ := strings.Cut(url, "/")
	host, _, _ = strings.Cut(host, ":")
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	return strings.EqualFold(host, "github.com") || strings.EqualFold(host, "www.github.com")
}

// githubWebURL is the page of a remote on GitHub for a URL such as
// https://github.com/o/r, git@github.com:o/r or ssh://git@github.com/o/r,
// or empty when the remote is not on GitHub.
func githubWebURL(remote string) string {
	if !onGitHub(remote) {
		return ""
	}
	var path string
	if _, rest, ok := strings.Cut(remote, "://"); ok {
		_, path, _ = strings.Cut(rest, "/")
	} else {
		_, path, _ = strings.Cut(remote, ":")
		path = strings.TrimPrefix(path, "/")
	}
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git")
	if path == "" {
		return ""
	}
	return "https://github.com/" + path
}

// Checkout is one of a repository's worktrees.
type Checkout struct {
	// Path is the worktree's top; Branch its checked out branch, empty for
	// a detached HEAD; Head the commit it has checked out; Locked reports
	// whether the worktree is locked against pruning and removal.
	Path, Branch, Head string
	Locked             bool
}

// Checkouts lists the worktrees of the repository containing path, its main
// worktree first, leaving out bare and pruned ones.
func (g Git) Checkouts(path string) ([]Checkout, error) {
	out, err := g.Run(path, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var list []Checkout
	var cur Checkout
	skip, goos := false, g.os()
	flush := func() {
		if cur.Path != "" && !skip {
			list = append(list, cur)
		}
		cur, skip = Checkout{}, false
	}
	for field := range strings.SplitSeq(out, "\x00") {
		switch key, value, _ := strings.Cut(field, " "); key {
		case "":
			flush()
		case "worktree":
			cur.Path = host.Clean(goos, host.FromSlash(goos, value))
		case "HEAD":
			cur.Head = value
		case "branch":
			cur.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "locked":
			cur.Locked = true
		case "bare", "prunable":
			skip = true
		}
	}
	flush()
	return list, nil
}

// FileChange is a file a worktree or commit changes.
type FileChange struct {
	// Path is the file's path relative to the worktree's top, with forward
	// slashes; OldPath is its earlier path, which differs only for renames.
	Path, OldPath string
	// Status is Git's letter: A added, including untracked files, M modified,
	// D deleted, R renamed or T changed in type.
	Status byte
	// Added and Deleted count changed lines; both are zero for a binary
	// file.
	Added, Deleted int
	// Area tells a worktree's staged changes from its unstaged ones.
	Area Area
	// Commit, when set, holds the file's new version instead of
	// Changes.To, as for a stash's untracked files.
	Commit string
}

// Area is where a worktree's change lies.
type Area uint8

const (
	// AreaAll compares the worktree or a commit with Changes.From,
	// whatever the index holds.
	AreaAll Area = iota
	// AreaStaged compares the index with Changes.From.
	AreaStaged
	// AreaUnstaged compares the worktree with the index.
	AreaUnstaged
)

// Changes are the files a worktree changes since a commit, or a commit
// changes since its first parent, or the files a commit or worktree holds.
type Changes struct {
	// Top is the worktree's top and From the commit the files compare with,
	// empty before a root commit. To is the commit holding the files' new
	// versions, or empty for the worktree's files.
	Top, From, To string
	Files         []FileChange
}

// WorktreeChanges lists the files the worktree containing path changes since
// it forked from base, including uncommitted and untracked ones, sorted by
// path. Without a base it lists only uncommitted work.
func (g Git) WorktreeChanges(path, base string) (Changes, error) {
	top, err := g.Top(path)
	if err != nil {
		return Changes{}, err
	}
	from := "HEAD"
	if base != "" {
		if from, err = g.Run(top, "merge-base", base, "HEAD"); err != nil {
			return Changes{}, err
		}
	}
	// Pin the commit so the files read later match this list.
	if from, err = g.Run(top, "rev-parse", "--verify", from+"^{commit}"); err != nil {
		return Changes{}, err
	}
	changes := Changes{Top: top, From: from}
	if changes.Files, err = g.diffFiles(top, "diff", from); err != nil {
		return Changes{}, err
	}
	untracked, err := g.untracked(top)
	if err != nil {
		return Changes{}, err
	}
	changes.Files = g.withUntracked(changes, changes.Files, untracked)
	slices.SortFunc(changes.Files, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	return changes, nil
}

// WorktreeStatus lists the changes the index of the worktree containing path
// stages since its checked out commit, then those of the worktree since the
// index, including untracked files, each sorted by path. Before the first
// commit, every staged file is an addition and From is empty.
func (g Git) WorktreeStatus(path string) (Changes, error) {
	top, err := g.Top(path)
	if err != nil {
		return Changes{}, err
	}
	changes := Changes{Top: top}
	staged := []string{"diff", "--cached"}
	if head, err := g.Run(top, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err == nil && head != "" {
		// Pin the commit so the files read later match this list.
		changes.From = head
		staged = append(staged, head)
	}
	index, err := g.diffFiles(top, staged...)
	if err != nil {
		return Changes{}, err
	}
	worktree, err := g.diffFiles(top, "diff")
	if err != nil {
		return Changes{}, err
	}
	untracked, err := g.untracked(top)
	if err != nil {
		return Changes{}, err
	}
	changes.Files = make([]FileChange, 0, len(index)+len(worktree)+len(untracked))
	for _, f := range index {
		// A conflicted file has no single staged version; it lists as
		// unstaged.
		if f.Status != 'U' {
			f.Area = AreaStaged
			changes.Files = append(changes.Files, f)
		}
	}
	worktree = append(worktree, untracked...)
	// An unmerged file can appear as both U and M in the worktree diff;
	// keep one row, preferring the conflict. Sorting first lets us
	// deduplicate adjacent paths in place without allocating a map.
	if len(worktree) > 1 {
		slices.SortStableFunc(worktree, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
		n := 1
		for i := 1; i < len(worktree); i++ {
			f := worktree[i]
			if f.Path == worktree[n-1].Path {
				if f.Status == 'U' {
					worktree[n-1] = f
				}
				continue
			}
			worktree[n] = f
			n++
		}
		worktree = worktree[:n]
	}
	for _, f := range worktree {
		f.Area = AreaUnstaged
		changes.Files = append(changes.Files, f)
	}
	return changes, nil
}

// joinPathsSlab packs joined paths for top + names into a single string
// allocation on Unix-like hosts when top is clean and non-empty.
func joinPathsSlab(goos, top string, names []string) (slab string, ok bool) {
	if goos == "windows" || top == "" {
		return "", false
	}
	topTrim := strings.TrimSuffix(top, "/")
	total := 0
	for _, name := range names {
		if name == "" || name[0] == '/' || strings.Contains(name, "//") || strings.Contains(name, "..") {
			return "", false
		}
		total += len(topTrim) + 1 + len(name)
	}
	var b strings.Builder
	b.Grow(total)
	for _, name := range names {
		b.WriteString(topTrim)
		b.WriteByte('/')
		b.WriteString(name)
	}
	return b.String(), true
}

// untracked lists the worktree's untracked files at top as additions.
func (g Git) untracked(top string) ([]FileChange, error) {
	raw, err := g.outputString(readTimeout, top, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	est := strings.Count(raw, "\x00")
	names := make([]string, 0, est)
	rem := raw
	for len(rem) > 0 {
		var name string
		if idx := strings.IndexByte(rem, 0); idx >= 0 {
			name, rem = rem[:idx], rem[idx+1:]
		} else {
			name, rem = rem, ""
		}
		if name != "" {
			names = append(names, name)
		}
	}
	files := make([]FileChange, 0, len(names))
	ctx, cancel := context.WithTimeout(g.context(), readTimeout)
	defer cancel()
	h := g.host()
	goos := h.OS()
	if slab, ok := joinPathsSlab(goos, top, names); ok {
		prefixLen := len(strings.TrimSuffix(top, "/")) + 1
		off := 0
		for _, name := range names {
			n := prefixLen + len(name)
			full := slab[off : off+n]
			off += n
			files = append(files, FileChange{Path: name, OldPath: name, Status: 'A',
				Added: textLinesOn(ctx, h, full)})
		}
		return files, nil
	}
	for _, name := range names {
		full := host.Join(goos, top, host.FromSlash(goos, name))
		files = append(files, FileChange{Path: name, OldPath: name, Status: 'A',
			Added: textLinesOn(ctx, h, full)})
	}
	return files, nil
}

func textLinesOn(ctx context.Context, h host.Host, path string) int {
	if info, err := h.Lstat(ctx, path); err != nil || !info.Mode.IsRegular() {
		return 0
	}
	data, err := h.ReadFile(ctx, path)
	if err != nil || isBinary(data) {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// withUntracked adds untracked to files, which changes compares, listing
// each path once. A file removed from the index but still on disk is both
// deleted and untracked; it lists as modified, with the lines its two
// versions differ in. A stash also saves such a file with its tracked
// ones, which list it already.
func (g Git) withUntracked(changes Changes, files, untracked []FileChange) []FileChange {
	listed := map[string]int{}
	for i, f := range files {
		listed[f.Path] = i
	}
	for _, u := range untracked {
		i, ok := listed[u.Path]
		if !ok {
			files = append(files, u)
			continue
		}
		f := &files[i]
		if f.Status != 'D' {
			continue
		}
		f.Status, f.Commit, f.Added, f.Deleted = 'M', u.Commit, 0, 0
		if before, after, err := g.FileVersions(changes, *f); err == nil && !isBinary(before) && !isBinary(after) {
			f.Added, f.Deleted = lineStats(before, after)
		}
	}
	return files
}

func nextNulField(s string) (field, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	if i := strings.IndexByte(s, 0); i >= 0 {
		return s[:i], s[i+1:], true
	}
	return s, "", true
}

// diffFiles lists the files a diff command reports, with their changed
// lines. diff is the command and its revisions, as "diff" and a commit.
func (g Git) diffFiles(top string, diff ...string) ([]FileChange, error) {
	var argBuf [8]string
	args := append(argBuf[:0], "--no-optional-locks", diff[0], "--name-status", "-z", "-M")
	args = append(args, diff[1:]...)
	s, err := g.outputString(readTimeout, top, args...)
	if err != nil {
		return nil, err
	}
	files := make([]FileChange, 0, strings.Count(s, "\x00")/2)
	for {
		status, rest, ok := nextNulField(s)
		if !ok || status == "" {
			break
		}
		p1, rest, ok := nextNulField(rest)
		if !ok {
			break
		}
		f := FileChange{Status: status[0], Path: p1, OldPath: p1}
		if f.Status == 'R' || f.Status == 'C' {
			if p2, rest2, ok2 := nextNulField(rest); ok2 {
				f.Path = p2
				rest = rest2
			}
		}
		if f.Status == 'C' {
			// A copy leaves its source in place, so it shows as an addition.
			f.Status, f.OldPath = 'A', f.Path
		}
		files = append(files, f)
		s = rest
	}
	return files, g.countLines(top, files, diff)
}

func nextNulFieldBytes(b []byte) (field, rest []byte, ok bool) {
	if len(b) == 0 {
		return nil, nil, false
	}
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return b[:i], b[i+1:], true
	}
	return b, nil, true
}

// countLines fills in the changed lines of files, as the diff command reports.
func (g Git) countLines(top string, files []FileChange, diff []string) error {
	var argBuf [8]string
	args := append(argBuf[:0], "--no-optional-locks", diff[0], "--numstat", "-z", "-M")
	args = append(args, diff[1:]...)
	out, release, err := g.outputBuf(readTimeout, top, args...)
	if err != nil {
		return err
	}
	defer release()
	type counts struct{ added, deleted int }
	var lines map[string]counts
	inOrder := true
	idx := 0
	rem := out
	for {
		field, rest, ok := nextNulFieldBytes(rem)
		if !ok || len(field) == 0 {
			break
		}
		tab1 := bytes.IndexByte(field, '\t')
		if tab1 < 0 {
			break
		}
		addBytes := field[:tab1]
		afterAdd := field[tab1+1:]
		tab2 := bytes.IndexByte(afterAdd, '\t')
		if tab2 < 0 {
			break
		}
		delBytes := afterAdd[:tab2]
		pathBytes := afterAdd[tab2+1:]
		if len(pathBytes) == 0 {
			// A rename lists its old path, then its new one.
			_, afterOld, okOld := nextNulFieldBytes(rest)
			if okOld {
				if newPath, afterNew, okNew := nextNulFieldBytes(afterOld); okNew {
					pathBytes = newPath
					rest = afterNew
				}
			}
		}
		// Binary files report "-", which counts as zero.
		var added, deleted int
		if len(addBytes) > 0 && addBytes[0] != '-' {
			if v, err := strconv.ParseInt(string(addBytes), 10, 64); err == nil {
				added = int(v)
			}
		}
		if len(delBytes) > 0 && delBytes[0] != '-' {
			if v, err := strconv.ParseInt(string(delBytes), 10, 64); err == nil {
				deleted = int(v)
			}
		}
		if inOrder {
			if idx < len(files) && stringEqualBytes(files[idx].Path, pathBytes) {
				files[idx].Added, files[idx].Deleted = added, deleted
				idx++
			} else {
				inOrder = false
				lines = make(map[string]counts, len(files))
				for j := 0; j < idx; j++ {
					lines[files[j].Path] = counts{files[j].Added, files[j].Deleted}
				}
				lines[string(pathBytes)] = counts{added, deleted}
			}
		} else {
			lines[string(pathBytes)] = counts{added, deleted}
		}
		rem = rest
	}
	if !inOrder {
		for i := range files {
			c := lines[files[i].Path]
			files[i].Added, files[i].Deleted = c.added, c.deleted
		}
	}
	return nil
}

// textLines counts the lines of a regular file as Git's numstat would, or
// returns 0 for unreadable files and those Git treats as binary.
func (g Git) textLines(path string) int {
	if info, err := g.lstat(path); err != nil || !info.Mode.IsRegular() {
		return 0
	}
	data, err := g.readFile(path)
	if err != nil || isBinary(data) {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// isBinary reports a file Git would treat as binary.
func isBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0
}

// FileVersions reads a changed file at the commit changes compare with and
// in the worktree, or at the commit changes are of. A staged change reads
// its new version from the index, and an unstaged one its old version. The
// side a change lacks, before an addition or after a deletion, is nil. A
// symbolic link reads as its target, as Git stores it.
func (g Git) FileVersions(changes Changes, f FileChange) (before, after []byte, err error) {
	if f.Status != 'A' {
		if f.Area == AreaUnstaged {
			before, err = g.IndexFile(changes.Top, f.OldPath)
		} else {
			before, err = g.FileAt(changes.Top, changes.From, f.OldPath)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	if f.Status == 'D' {
		return before, nil, nil
	}
	if f.Area == AreaStaged {
		after, err = g.IndexFile(changes.Top, f.Path)
		return before, after, err
	}
	if f.Commit != "" {
		after, err = g.FileAt(changes.Top, f.Commit, f.Path)
		return before, after, err
	}
	if changes.To != "" {
		after, err = g.FileAt(changes.Top, changes.To, f.Path)
		return before, after, err
	}
	name := g.join(changes.Top, f.Path)
	info, err := g.lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if info.Mode&fs.ModeSymlink != 0 {
		target, err := file(g, func(ctx context.Context, h host.Host) (string, error) { return h.Readlink(ctx, name) })
		return before, []byte(host.ToSlash(g.os(), target)), err
	}
	after, err = g.readFile(name)
	return before, after, err
}

// FileAt reads the file at path, relative to the repository's top, in commit.
func (g Git) FileAt(top, commit, path string) ([]byte, error) {
	return g.output(readTimeout, top, "cat-file", "blob", commit+":"+path)
}

// IndexFile reads the file at path, relative to the repository's top, as
// the index stages it.
func (g Git) IndexFile(top, path string) ([]byte, error) {
	return g.output(readTimeout, top, "cat-file", "blob", ":"+path)
}

// pathsOf lists the paths files change, both of a rename's.
func pathsOf(files []FileChange) []string {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
		if f.OldPath != "" && f.OldPath != f.Path {
			paths = append(paths, f.OldPath)
		}
	}
	return paths
}

// Stage stages the worktree's versions of files in the worktree at top,
// their deletion included.
func (g Git) Stage(top string, files ...FileChange) error {
	_, err := g.Run(top, append([]string{"--literal-pathspecs", "add", "--all", "--"}, pathsOf(files)...)...)
	return err
}

// Unstage puts the checked out commit's versions of files back in the index
// of the worktree at top, leaving the worktree as it is. Before the first
// commit, it removes them from the index.
func (g Git) Unstage(top string, files ...FileChange) error {
	args := []string{"--literal-pathspecs", "restore", "--staged", "--"}
	if g.Unborn(top) {
		args = []string{"--literal-pathspecs", "rm", "--cached", "--quiet", "-r", "--"}
	}
	_, err := g.Run(top, append(args, pathsOf(files)...)...)
	return err
}

// Discard drops the worktree's changes to files at top that are not
// staged: a tracked file returns to its index version and an untracked one
// is deleted.
func (g Git) Discard(top string, files ...FileChange) error {
	paths := pathsOf(files)
	out, err := g.Run(top, append([]string{"--literal-pathspecs", "ls-files", "--others", "--exclude-standard", "-z", "--"}, paths...)...)
	if err != nil {
		return err
	}
	untracked := map[string]bool{}
	for name := range strings.SplitSeq(out, "\x00") {
		untracked[name] = name != ""
	}
	var tracked, deleted []string
	for _, p := range paths {
		if untracked[p] {
			deleted = append(deleted, p)
		} else {
			tracked = append(tracked, p)
		}
	}
	if len(tracked) > 0 {
		if _, err := g.Run(top, append([]string{"--literal-pathspecs", "restore", "--worktree", "--"}, tracked...)...); err != nil {
			return err
		}
	}
	if len(deleted) > 0 {
		_, err = g.Run(top, append([]string{"--literal-pathspecs", "clean", "--force", "--quiet", "--"}, deleted...)...)
	}
	return err
}

// RestoreFile gives path, relative to the worktree at top, the version
// commit holds in both the worktree and the index, deleting it when commit
// has no such file.
func (g Git) RestoreFile(top, commit, path string) error {
	out, err := g.Run(top, "--literal-pathspecs", "ls-tree", "-r", "--name-only", "-z", commit, "--", path)
	if err != nil {
		return err
	}
	listed := false
	prefix := strings.TrimSuffix(path, "/") + "/"
	for name := range strings.SplitSeq(out, "\x00") {
		if name == path || strings.HasPrefix(name, prefix) {
			listed = true
			break
		}
	}
	if listed {
		_, err = g.Run(top, "--literal-pathspecs", "restore", "--source="+commit, "--staged", "--worktree", "--", path)
		return err
	}
	if _, err = g.Run(top, "--literal-pathspecs", "rm", "--force", "--ignore-unmatch", "--quiet", "--", path); err != nil {
		return err
	}
	_, err = g.Run(top, "--literal-pathspecs", "clean", "--force", "-x", "--quiet", "--", path)
	return err
}

// StageText stages text as the version of the file at path, relative to the
// worktree's top, keeping the mode the index or checked out commit gives it,
// else the worktree file's.
func (g Git) StageText(top, path string, text []byte) error {
	mode, err := g.fileMode(top, path)
	if err != nil {
		return err
	}
	blob, err := g.outputWith(readTimeout, top, text, "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}
	_, err = g.Run(top, "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(string(blob))+","+path)
	return err
}

func (g Git) fileMode(top, path string) (string, error) {
	out, err := g.Run(top, "--literal-pathspecs", "ls-files", "--stage", "--", path)
	if err != nil {
		return "", err
	}
	if mode, _, ok := strings.Cut(out, " "); ok {
		return mode, nil
	}
	if !g.Unborn(top) {
		if out, err = g.Run(top, "--literal-pathspecs", "ls-tree", "HEAD", "--", path); err != nil {
			return "", err
		}
		if mode, _, ok := strings.Cut(out, " "); ok {
			return mode, nil
		}
	}
	if info, err := g.stat(g.join(top, path)); err == nil && info.Mode&0o111 != 0 {
		return "100755", nil
	}
	return "100644", nil
}

// Commit records what the index of the worktree at top stages as a new
// commit with message, cleaned up as Git's editor would.
func (g Git) Commit(top, message string) error {
	_, err := g.outputWith(networkTimeout, top, []byte(message), "commit", "--quiet", "--cleanup=strip", "--file=-")
	return err
}

// CommitChanges lists the files a commit changes since its first parent, or
// adds as a root commit, sorted by path. It runs in the repository
// containing path.
func (g Git) CommitChanges(path, hash string) (Changes, error) {
	top, err := g.Top(path)
	if err != nil {
		return Changes{}, err
	}
	changes := Changes{Top: top, To: hash}
	diff := []string{"diff-tree", "-r", "--root", "--no-commit-id", hash}
	if parent, err := g.Run(top, "rev-parse", "--verify", "--quiet", hash+"^1"); err == nil && parent != "" {
		changes.From = parent
		diff = []string{"diff", parent, hash}
	}
	if changes.Files, err = g.diffFiles(top, diff...); err != nil {
		return Changes{}, err
	}
	slices.SortFunc(changes.Files, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	return changes, nil
}

// CommitFiles lists every file of a commit, sorted by path, as additions
// whose versions FileVersions reads from the commit. It runs in the
// repository containing path.
func (g Git) CommitFiles(path, hash string) (Changes, error) {
	top, err := g.Top(path)
	if err != nil {
		return Changes{}, err
	}
	out, err := g.outputString(readTimeout, top, "ls-tree", "-r", "--name-only", "-z", hash)
	if err != nil {
		return Changes{}, err
	}
	files := Changes{Top: top, To: hash}
	if len(out) == 0 {
		return files, nil
	}
	est := strings.Count(out, "\x00")
	list := make([]FileChange, 0, est)
	rem := out
	sorted := true
	prev := ""
	for len(rem) > 0 {
		var name string
		if idx := strings.IndexByte(rem, 0); idx >= 0 {
			name, rem = rem[:idx], rem[idx+1:]
		} else {
			name, rem = rem, ""
		}
		if name != "" {
			if sorted && prev != "" && name < prev {
				sorted = false
			}
			prev = name
			list = append(list, FileChange{Path: name, OldPath: name, Status: 'A'})
		}
	}
	if !sorted {
		slices.SortFunc(list, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	}
	files.Files = list
	return files, nil
}

// WorktreeFiles lists every file of the worktree containing path, tracked or
// untracked but not ignored, sorted by path, as additions whose versions
// FileVersions reads from the worktree. Deleted files and submodules stay
// out.
func (g Git) WorktreeFiles(path string) (Changes, error) {
	top, err := g.Top(path)
	if err != nil {
		return Changes{}, err
	}
	out, err := g.outputString(readTimeout, top, "--no-optional-locks", "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return Changes{}, err
	}
	files := Changes{Top: top}
	if len(out) == 0 {
		return files, nil
	}
	est := strings.Count(out, "\x00")
	namesPtr := gitStringSlicePool.Get().(*[]string)
	names := slices.Grow((*namesPtr)[:0], est)
	defer func() {
		if cap(names) <= 1<<15 {
			clear(names)
			*namesPtr = names[:0]
			gitStringSlicePool.Put(namesPtr)
		}
	}()
	rem := out
	sorted := true
	hasDup := false
	prev := ""
	for len(rem) > 0 {
		var name string
		if idx := strings.IndexByte(rem, 0); idx >= 0 {
			name, rem = rem[:idx], rem[idx+1:]
		} else {
			name, rem = rem, ""
		}
		if name == "" {
			continue
		}
		if prev != "" {
			if name < prev {
				sorted = false
			} else if name == prev {
				hasDup = true
				continue
			}
		}
		prev = name
		names = append(names, name)
	}
	if !sorted {
		slices.Sort(names)
		names = slices.Compact(names)
	} else if hasDup {
		names = slices.Compact(names)
	}
	ctx, cancel := context.WithTimeout(g.context(), readTimeout)
	defer cancel()
	h := g.host()
	goos := h.OS()
	list := make([]FileChange, 0, len(names))
	if slab, ok := joinPathsSlab(goos, top, names); ok {
		prefixLen := len(strings.TrimSuffix(top, "/")) + 1
		off := 0
		for _, name := range names {
			n := prefixLen + len(name)
			full := slab[off : off+n]
			off += n
			if info, err := h.Lstat(ctx, full); err == nil && !info.IsDir() {
				list = append(list, FileChange{Path: name, OldPath: name, Status: 'A'})
			}
		}
	} else {
		for _, name := range names {
			full := host.Join(goos, top, host.FromSlash(goos, name))
			if info, err := h.Lstat(ctx, full); err == nil && !info.IsDir() {
				list = append(list, FileChange{Path: name, OldPath: name, Status: 'A'})
			}
		}
	}
	files.Files = list
	return files, nil
}

// Tracking is how a checkout's branch compares with its upstream.
type Tracking struct {
	// Branch is the checked out branch, empty for a detached HEAD, and
	// Upstream the branch it tracks, empty when it tracks none.
	Branch, Upstream string
	// Ahead counts the commits a push would send: those the upstream
	// lacks, or without one those no remote branch has. Behind counts
	// those a pull would bring.
	Ahead, Behind int
}

// Tracking compares the branch checked out at path with its upstream.
func (g Git) Tracking(path string) (Tracking, error) {
	var t Tracking
	t.Branch, _ = g.Run(path, "symbolic-ref", "--quiet", "--short", "HEAD")
	if t.Branch == "" {
		return t, nil
	}
	if g.Unborn(path) {
		if upstream, err := g.Run(path, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
			t.Upstream = upstream
		}
		return t, nil
	}
	if upstream, err := g.Run(path, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		t.Upstream = upstream
		out, err := g.Run(path, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
		if err != nil {
			t.Upstream = ""
			return t, err
		}
		if counts := strings.Fields(out); len(counts) == 2 {
			t.Ahead, _ = strconv.Atoi(counts[0])
			t.Behind, _ = strconv.Atoi(counts[1])
		}
		return t, nil
	}
	out, err := g.Run(path, "rev-list", "--count", "HEAD", "--not", "--remotes")
	if err != nil {
		return t, err
	}
	t.Ahead, _ = strconv.Atoi(out)
	return t, nil
}

// GitDir returns the directory holding the refs and HEADs of the repository
// containing path, shared by all of its worktrees.
func (g Git) GitDir(path string) (string, error) {
	dir, err := g.Run(path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return host.Clean(g.os(), dir), nil
}

// Fetch updates the remote branches and tags of every remote of the
// repository containing path, dropping remote branches their remote no
// longer has.
func (g Git) Fetch(path string) error {
	return g.network(path, "fetch", "--all", "--prune", "--quiet")
}

// FetchBranch updates one remote branch of the repository containing path,
// with the tags pointing into its commits.
func (g Git) FetchBranch(path, remote, branch string) error {
	return g.network(path, "fetch", "--quiet", remote, "refs/heads/"+branch)
}

// FetchRemote updates the remote branches and tags of one remote of the
// repository containing path, dropping remote branches the remote no longer
// has.
func (g Git) FetchRemote(path, remote string) error {
	return g.network(path, "fetch", "--prune", "--quiet", remote)
}

// AddRemote adds a remote to the repository containing path.
func (g Git) AddRemote(path, name, url string) error {
	_, err := g.Run(path, "remote", "add", name, url)
	return err
}

// RenameRemote renames a remote of the repository containing path, moving
// its remote branches and configuration too.
func (g Git) RenameRemote(path, name, newName string) error {
	_, err := g.Run(path, "remote", "rename", name, newName)
	return err
}

// SetRemoteURL changes the fetch URL of a remote of the repository
// containing path; a push URL that is not set separately follows it.
func (g Git) SetRemoteURL(path, remote, url string) error {
	_, err := g.Run(path, "remote", "set-url", remote, url)
	return err
}

// DeleteRemote removes a remote of the repository containing path, with its
// remote branches and configuration.
func (g Git) DeleteRemote(path, remote string) error {
	_, err := g.Run(path, "remote", "remove", remote)
	return err
}

// Remotes are the remotes and branches a fetch, pull or push chooses from.
type Remotes struct {
	// Current is the checked out branch, empty for a detached HEAD.
	Current string
	// Names lists the remotes, and Branches each one's branches by remote.
	Names    []string
	Branches map[string][]string
	// Local lists the local branches, and Upstreams the one each tracks on
	// a remote, by branch.
	Local     []string
	Upstreams map[string]RemoteBranch
}

// RemoteBranch is a branch of a remote.
type RemoteBranch struct {
	Remote, Branch string
}

// Remotes reads the remotes and branches of the repository containing path.
func (g Git) Remotes(path string) (Remotes, error) {
	r := Remotes{Branches: map[string][]string{}, Upstreams: map[string]RemoteBranch{}}
	r.Current, _ = g.Run(path, "symbolic-ref", "--quiet", "--short", "HEAD")
	out, err := g.Run(path, "remote")
	if err != nil {
		return r, err
	}
	r.Names = strings.Fields(out)
	raw, err := g.outputString(readTimeout, path, "for-each-ref", "--format=%(refname)%00%(upstream:remotename)%00%(upstream:remoteref)",
		"refs/heads", "refs/remotes")
	if err != nil {
		return r, err
	}
	out = strings.TrimSpace(raw)
	if out == "" {
		return r, nil
	}
	est := strings.Count(out, "\n") + 1
	r.Local = make([]string, 0, max(8, est/2))
	r.Upstreams = make(map[string]RemoteBranch, max(8, est/2))
	r.Branches = make(map[string][]string, len(r.Names))
	perRemote := max(8, est/(2*max(1, len(r.Names))))
	for len(out) > 0 {
		var line string
		if idx := strings.IndexByte(out, '\n'); idx >= 0 {
			line, out = out[:idx], out[idx+1:]
		} else {
			line, out = out, ""
		}
		f0, rest, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		f1, f2, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		if branch, ok := strings.CutPrefix(f0, "refs/heads/"); ok {
			r.Local = append(r.Local, branch)
			if upstream, ok := strings.CutPrefix(f2, "refs/heads/"); ok && slices.Contains(r.Names, f1) {
				r.Upstreams[branch] = RemoteBranch{f1, upstream}
			}
			continue
		}
		name, _ := strings.CutPrefix(f0, "refs/remotes/")
		// Remote names may contain slashes, so the longest matching one
		// owns the branch.
		remote := ""
		for _, n := range r.Names {
			if len(n) > len(remote) && len(name) > len(n) && name[len(n)] == '/' && strings.HasPrefix(name, n) {
				remote = n
			}
		}
		if remote != "" {
			if branch := name[len(remote)+1:]; branch != "HEAD" {
				list := r.Branches[remote]
				if list == nil {
					list = make([]string, 0, perRemote)
				}
				r.Branches[remote] = append(list, branch)
			}
		}
	}
	return r, nil
}

// DefaultRemote is the remote a branch without an upstream is published
// to: origin, else the only remote.
func (r Remotes) DefaultRemote() string {
	switch {
	case slices.Contains(r.Names, "origin"):
		return "origin"
	case len(r.Names) == 1:
		return r.Names[0]
	}
	return ""
}

// PullOptions choose what a pull brings and how.
type PullOptions struct {
	// Remote and Branch are where the commits come from.
	Remote, Branch string
	// Rebase replays the local commits onto the pulled ones instead of
	// merging, and Stash sets uncommitted changes aside meanwhile.
	Rebase, Stash bool
}

// Pull brings a remote branch's commits into the branch checked out at path,
// fast-forwarding when it can, else merging or rebasing as o chooses. A
// merge takes Git's default message without opening an editor.
func (g Git) Pull(path string, o PullOptions) error {
	args := []string{"pull", "--quiet", "--no-edit", "--no-rebase", "--no-autostash"}
	if o.Rebase {
		args[3] = "--rebase"
	}
	if o.Stash {
		args[4] = "--autostash"
	}
	return g.network(path, append(args, o.Remote, "refs/heads/"+o.Branch)...)
}

// PushOptions choose what a push sends and where.
type PushOptions struct {
	// Branch is the local branch, sent to To on Remote.
	Branch, Remote, To string
	// Tags also sends every tag, and Force replaces the remote branch even
	// when the push drops its commits, unless it changed since last fetched.
	Tags, Force bool
}

// PushBranch sends a local branch of the repository containing path to a
// remote branch. A branch without an upstream then tracks it.
func (g Git) PushBranch(path string, o PushOptions) error {
	if o.Branch == "" {
		return ErrDetached
	}
	if o.Remote == "" {
		return ErrNoRemote
	}
	args := []string{"push", "--quiet"}
	if o.Tags {
		args = append(args, "--tags")
	}
	if o.Force {
		args = append(args, "--force-with-lease")
	}
	if _, err := g.Run(path, "rev-parse", "--abbrev-ref", "--symbolic-full-name", o.Branch+"@{upstream}"); err != nil {
		args = append(args, "--set-upstream")
	}
	return g.network(path, append(args, o.Remote, "refs/heads/"+o.Branch+":refs/heads/"+o.To)...)
}

// GitHubCLI returns the path of the GitHub CLI, gh, on the host, or empty
// when it has none.
func (g Git) GitHubCLI() string {
	p, err := g.host().LookPath(g.context(), "gh")
	if err != nil {
		return ""
	}
	return p
}

// CreateGitHubRepository creates a GitHub repository with the GitHub CLI
// and adds it to the repository containing path as the remote origin,
// without pushing. name is NAME for the signed-in account or OWNER/NAME.
func (g Git) CreateGitHubRepository(path, name string, private bool) error {
	visibility := "--public"
	if private {
		visibility = "--private"
	}
	args := []string{"repo", "create", name, visibility, "--source", path, "--remote", "origin"}
	quiet := []string{"GH_PROMPT_DISABLED=1", "GIT_TERMINAL_PROMPT=0", "NO_COLOR=1"}
	gh := g.GitHubCLI()
	if gh == "" {
		return ErrNoGitHubCLI
	}
	_, err := g.program(networkTimeout, gh, path, nil, quiet, args...)
	return err
}

// DeleteBranch deletes a local branch of the repository containing path.
// Like git branch -d, it refuses a branch checked out in any worktree, and
// one of UnmergedBranches unless force deletes it with its commits.
func (g Git) DeleteBranch(path, branch string, force bool) error {
	flag := "--delete"
	if force {
		flag = "-D"
	}
	_, err := g.Run(path, "branch", flag, branch)
	return err
}

// DeleteWorktreeBranch removes the worktree at dir, which has branch checked
// out, then deletes branch as DeleteBranch does. Without force it fails with
// ErrNotMerged before removing anything when the branch is unmerged, and
// like git worktree remove it keeps a worktree with changes or untracked
// files.
func (g Git) DeleteWorktreeBranch(path, dir, branch string, force bool) error {
	if !force {
		unmerged, err := g.UnmergedBranches(path)
		if err != nil {
			return err
		}
		if unmerged[branch] {
			return ErrNotMerged
		}
	}
	if _, err := g.Run(path, "worktree", "remove", dir); err != nil {
		return err
	}
	return g.DeleteBranch(path, branch, force)
}

// UnmergedBranches returns the local branches git branch -d refuses to
// delete in the worktree at path because their commits would be lost: those
// with commits their upstream lacks, or HEAD lacks when the upstream is
// unset or gone.
func (g Git) UnmergedBranches(path string) (map[string]bool, error) {
	out, err := g.Run(path, "for-each-ref", "--format=%(refname)%00%(upstream)%00%(upstream:track)", "refs/heads")
	if err != nil {
		return nil, err
	}
	head, err := g.Run(path, "for-each-ref", "--no-merged=HEAD", "--format=%(refname)", "refs/heads")
	if err != nil {
		return nil, err
	}
	outsideHead := make(map[string]bool)
	for rem := head; len(rem) > 0; {
		var line string
		if idx := strings.IndexByte(rem, '\n'); idx >= 0 {
			line, rem = rem[:idx], rem[idx+1:]
		} else {
			line, rem = rem, ""
		}
		outsideHead[line] = true
	}
	unmerged := make(map[string]bool)
	for rem := out; len(rem) > 0; {
		var line string
		if idx := strings.IndexByte(rem, '\n'); idx >= 0 {
			line, rem = rem[:idx], rem[idx+1:]
		} else {
			line, rem = rem, ""
		}
		f0, rest, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		name, ok := strings.CutPrefix(f0, "refs/heads/")
		if !ok {
			continue
		}
		f1, f2, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		tracked := f1 != "" && f2 != "[gone]"
		if ahead, _ := trackCounts(f2); tracked && ahead > 0 || !tracked && outsideHead[f0] {
			unmerged[name] = true
		}
	}
	return unmerged, nil
}

// BranchDate is a local branch and the commit date of its tip.
type BranchDate struct {
	Name string
	Date time.Time
}

// BranchDates reads the local branches of the repository containing path
// with the commit date of each tip.
func (g Git) BranchDates(path string) ([]BranchDate, error) {
	out, err := g.Run(path, "for-each-ref", "--format=%(refname:short)%00%(committerdate:unix)", "refs/heads")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	dates := make([]BranchDate, 0, strings.Count(out, "\n")+1)
	for rem := out; len(rem) > 0; {
		var line string
		if idx := strings.IndexByte(rem, '\n'); idx >= 0 {
			line, rem = rem[:idx], rem[idx+1:]
		} else {
			line, rem = rem, ""
		}
		name, secStr, ok := strings.Cut(line, "\x00")
		if !ok || name == "" {
			continue
		}
		seconds, err := strconv.ParseInt(secStr, 10, 64)
		if err != nil {
			continue
		}
		dates = append(dates, BranchDate{Name: name, Date: time.Unix(seconds, 0)})
	}
	return dates, nil
}

// DeleteRemoteBranch deletes branch from remote and drops its remote
// branch. A branch the remote no longer has only loses its remote branch.
func (g Git) DeleteRemoteBranch(path, remote, branch string) error {
	err := g.network(path, "push", "--quiet", remote, "--delete", "refs/heads/"+branch)
	if err != nil && strings.Contains(err.Error(), "remote ref does not exist") {
		_, err = g.Run(path, "update-ref", "-d", "refs/remotes/"+remote+"/"+branch)
	}
	return err
}

// DeleteTag deletes a tag of the repository containing path.
func (g Git) DeleteTag(path, tag string) error {
	_, err := g.Run(path, "tag", "--delete", tag)
	return err
}

// DeleteRemoteTag deletes tag from remote, succeeding when the remote does
// not have it.
func (g Git) DeleteRemoteTag(path, remote, tag string) error {
	err := g.network(path, "push", "--quiet", remote, "--delete", "refs/tags/"+tag)
	if err != nil && strings.Contains(err.Error(), "remote ref does not exist") {
		return nil
	}
	return err
}

// Stash is an entry of a repository's stash list.
type Stash struct {
	// Hash is the stash's commit and Name its reflog name, as stash@{0}.
	Hash, Name, Message string
	Date                time.Time
}

// Stashes lists the stash of the repository containing path, newest first.
func (g Git) Stashes(path string) ([]Stash, error) {
	out, err := g.Run(path, "stash", "list", "--format=%H%x00%gd%x00%gs%x00%cI")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	stashes := make([]Stash, 0, strings.Count(out, "\n")+1)
	for rem := out; len(rem) > 0; {
		var line string
		if idx := strings.IndexByte(rem, '\n'); idx >= 0 {
			line, rem = rem[:idx], rem[idx+1:]
		} else {
			line, rem = rem, ""
		}
		f0, rest, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		f1, rest, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		f2, f3, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		date, _ := parseRFC3339(f3)
		stashes = append(stashes, Stash{Hash: f0, Name: f1, Message: f2, Date: date})
	}
	return stashes, nil
}

// SaveStash stashes the changes of the worktree containing path with
// message, untracked files too with untracked, failing with
// ErrNothingToStash when it saved nothing.
func (g Git) SaveStash(path, message string, untracked bool) error {
	return g.saveStash(path, message, untracked, nil)
}

// SaveStashFiles stashes the changes of files in the worktree containing
// path, untracked files among them included, failing with ErrNothingToStash
// when it saved nothing.
func (g Git) SaveStashFiles(path, message string, files []FileChange) error {
	var paths []string
	seen := map[string]bool{}
	for _, name := range pathsOf(files) {
		if name != "" && !seen[name] {
			seen[name] = true
			paths = append(paths, name)
		}
	}
	if len(paths) == 0 {
		return ErrNothingToStash
	}
	return g.saveStash(path, message, true, paths)
}

func (g Git) saveStash(path, message string, untracked bool, paths []string) error {
	before, _ := g.Run(path, "rev-parse", "--verify", "--quiet", "refs/stash")
	args := []string{"stash", "push", "--quiet"}
	if untracked {
		args = append(args, "--include-untracked")
	}
	if message != "" {
		args = append(args, "--message", message)
	}
	if len(paths) > 0 {
		args = append(append(args, "--"), paths...)
	}
	if _, err := g.Run(path, args...); err != nil {
		return err
	}
	if after, _ := g.Run(path, "rev-parse", "--verify", "--quiet", "refs/stash"); after == before {
		return ErrNothingToStash
	}
	return nil
}

// RenameStash stores hash under message and drops its old entry, keeping
// its tree and parents. It returns the new stash's hash.
func (g Git) RenameStash(path, hash, message string) (string, error) {
	details, err := g.Run(path, "show", "--no-patch", "--pretty=format:%T%x00%P", hash)
	if err != nil {
		return "", err
	}
	tree, parents, _ := strings.Cut(details, "\x00")
	args := []string{"commit-tree", tree}
	for _, parent := range strings.Fields(parents) {
		args = append(args, "-p", parent)
	}
	out, err := g.outputWith(readTimeout, path, []byte(message), append(args, "-F", "-")...)
	if err != nil {
		return "", err
	}
	renamed := strings.TrimSpace(string(out))
	if _, err := g.Run(path, "stash", "store", "--message", message, renamed); err != nil {
		return "", err
	}
	return renamed, g.DropStash(path, hash)
}

// DropStash drops the stash hash from the repository containing path.
func (g Git) DropStash(path, hash string) error {
	stashes, err := g.Stashes(path)
	if err != nil {
		return err
	}
	for _, s := range stashes {
		if s.Hash == hash {
			_, err = g.Run(path, "stash", "drop", "--quiet", s.Name)
			return err
		}
	}
	return nil
}

// PushTag sends tag to remote.
func (g Git) PushTag(path, remote, tag string) error {
	return g.network(path, "push", "--quiet", remote, "refs/tags/"+tag)
}

// CommitPatch returns the patch of a commit, including its message.
func (g Git) CommitPatch(path, hash string) ([]byte, error) {
	return g.output(readTimeout, path, "format-patch", "--stdout", "--max-count=1", hash)
}

// StashPatch returns the patch of the changes a stash saved, untracked
// files included.
func (g Git) StashPatch(path, hash string) ([]byte, error) {
	return g.output(readTimeout, path, "stash", "show", "-p", "--include-untracked", hash)
}

// ApplyStash applies the stash hash to the worktree containing path, then
// drops it with drop unless applying failed, such as on a conflict.
func (g Git) ApplyStash(path, hash string, drop bool) error {
	if _, err := g.Run(path, "stash", "apply", "--quiet", hash); err != nil || !drop {
		return err
	}
	// Dropping takes the stash's reflog name, which shifts as others come
	// and go.
	stashes, err := g.Stashes(path)
	if err != nil {
		return err
	}
	for _, s := range stashes {
		if s.Hash == hash {
			_, err = g.Run(path, "stash", "drop", "--quiet", s.Name)
			return err
		}
	}
	return nil
}

// StashChanges lists the files a stash changes since the commit it was
// saved on, with its untracked files as additions, sorted by path. It runs
// in the repository containing path.
func (g Git) StashChanges(path, hash string) (Changes, error) {
	top, err := g.Top(path)
	if err != nil {
		return Changes{}, err
	}
	from, err := g.Run(top, "rev-parse", "--verify", hash+"^1")
	if err != nil {
		return Changes{}, err
	}
	changes := Changes{Top: top, From: from, To: hash}
	if changes.Files, err = g.diffFiles(top, "diff", from, hash); err != nil {
		return Changes{}, err
	}
	// A stash saving untracked files keeps them in a root commit, its
	// third parent.
	if untracked, err := g.Run(top, "rev-parse", "--verify", "--quiet", hash+"^3"); err == nil && untracked != "" {
		files, err := g.diffFiles(top, "diff-tree", "-r", "--root", "--no-commit-id", untracked)
		if err != nil {
			return Changes{}, err
		}
		for i := range files {
			files[i].Commit = untracked
		}
		changes.Files = g.withUntracked(changes, changes.Files, files)
	}
	slices.SortFunc(changes.Files, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	return changes, nil
}

// CheckoutOptions choose what a checkout or a new worktree has checked out.
type CheckoutOptions struct {
	// Branch is an existing local branch when Start is empty, else a new
	// branch starting at Start; without one, Start is checked out detached.
	Branch, Start string
	// Track sets a new branch to track Start, a remote branch.
	Track bool
	// Changes is what a checkout does with uncommitted changes; a new
	// worktree leaves them where they are.
	Changes LocalChanges
}

// LocalChanges is what a checkout does with the worktree's uncommitted
// changes.
type LocalChanges int

const (
	// KeepChanges carries them along, refusing when they would be lost.
	KeepChanges LocalChanges = iota
	// StashChanges sets them aside, untracked files included, and applies
	// them again after the checkout.
	StashChanges
	// DiscardChanges drops the changes to tracked files; untracked files
	// stay.
	DiscardChanges
)

// args are the switch or worktree add arguments checking out o, with dir
// for a new worktree.
func (o CheckoutOptions) args(dir ...string) []string {
	switch {
	case o.Start == "":
		return append(dir, o.Branch)
	case o.Branch == "":
		return append(append([]string{"--detach"}, dir...), o.Start)
	}
	args := []string{"--no-track"}
	if o.Track {
		args[0] = "--track"
	}
	if len(dir) > 0 {
		return append(append(args, "-b", o.Branch), append(dir, o.Start)...)
	}
	return append(args, "--create", o.Branch, o.Start)
}

// Checkout switches the worktree at path as o chooses, doing with its
// uncommitted changes what o.Changes says. Stashed changes come back when the
// switch fails; when applying them again conflicts, the stash keeps them.
func (g Git) Checkout(path string, o CheckoutOptions) error {
	args := []string{"switch", "--quiet"}
	if o.Changes == DiscardChanges {
		args = append(args, "--discard-changes")
	}
	stashed := false
	if o.Changes == StashChanges {
		before, _ := g.Run(path, "rev-parse", "--quiet", "--verify", "refs/stash")
		if _, err := g.Run(path, "stash", "push", "--quiet", "--include-untracked"); err != nil {
			return err
		}
		after, _ := g.Run(path, "rev-parse", "--quiet", "--verify", "refs/stash")
		stashed = after != before
	}
	_, err := g.Run(path, append(args, o.args()...)...)
	if stashed {
		if _, popErr := g.Run(path, "stash", "pop", "--quiet", "--index"); err == nil {
			err = popErr
		}
	}
	return err
}

// AddWorktree checks out o in a new worktree at dir of the repository
// containing path.
func (g Git) AddWorktree(path, dir string, o CheckoutOptions) error {
	_, err := g.Run(path, append([]string{"worktree", "add", "--quiet"}, o.args(dir)...)...)
	return err
}

// IntegrateOptions choose how a merge or rebase brings in a revision.
type IntegrateOptions struct {
	// NoFastForward records a merge commit even when the branch could move
	// ahead; a rebase ignores it. Squash stages the merged changes without
	// committing them, and NoCommit stops before committing a merge whose
	// changes are staged; a rebase ignores both. Stash sets uncommitted
	// changes aside meanwhile, and UpdateRefs moves the local branches
	// pointing into the rebased commits with them.
	NoFastForward, Squash, NoCommit, Stash, UpdateRefs bool
}

// Merge merges rev into the branch checked out at path with Git's default
// message. A conflict stops it, leaving the conflicted files to resolve as
// git merge does.
func (g Git) Merge(path, rev string, o IntegrateOptions) error {
	args := []string{"merge", "--quiet", "--no-edit", "--no-autostash"}
	switch {
	case o.Squash:
		args = append(args, "--squash")
	case o.NoCommit:
		args = append(args, "--no-commit")
	case o.NoFastForward:
		args = append(args, "--no-ff")
	}
	if o.Stash {
		args[3] = "--autostash"
	}
	_, err := g.runFor(networkTimeout, path, append(args, rev)...)
	return err
}

// Rebase replays the commits of the branch checked out at path onto rev. A
// conflict stops it, leaving the rebase to continue or abort as git rebase
// does.
func (g Git) Rebase(path, rev string, o IntegrateOptions) error {
	args := []string{"rebase", "--quiet", "--no-autostash"}
	if o.Stash {
		args[2] = "--autostash"
	}
	if o.UpdateRefs {
		args = append(args, "--update-refs")
	}
	_, err := g.runFor(networkTimeout, path, append(args, rev)...)
	return err
}

// RebaseCheck is how a rebase is expected to go, as far as Git can tell
// without moving a ref.
type RebaseCheck int

const (
	// RebaseCheckUnknown means Git could not test the rebase, such as when
	// it lacks the replay command.
	RebaseCheckUnknown RebaseCheck = iota
	// RebaseCheckClean means the rebase is expected to apply without
	// conflicts.
	RebaseCheckClean
	// RebaseCheckConflict means the rebase is expected to stop at a
	// conflict.
	RebaseCheckConflict
)

// CheckRebase tests replaying the commits of source onto destination without
// updating any ref. It reports unknown when Git cannot run the test.
func (g Git) CheckRebase(path, source, destination string) (RebaseCheck, error) {
	base, err := g.Run(path, "merge-base", source, destination)
	if err != nil {
		return RebaseCheckUnknown, err
	}
	sha, err := g.Run(path, "rev-parse", "--verify", source+"^{commit}")
	if err != nil {
		return RebaseCheckUnknown, err
	}
	if sha == base {
		return RebaseCheckClean, nil
	}
	// --ref-action=print keeps the test from moving a ref, which newer
	// Git versions do otherwise.
	_, err = g.runFor(readTimeout, path, "replay", "--ref-action=print", "--onto", destination, base+".."+source)
	switch {
	case err == nil:
		return RebaseCheckClean, nil
	case strings.Contains(err.Error(), "is not a git command"), strings.Contains(err.Error(), "unknown subcommand"),
		strings.Contains(err.Error(), "unknown option"), strings.Contains(err.Error(), "unrecognized argument"),
		strings.Contains(err.Error(), "usage:"):
		return RebaseCheckUnknown, nil
	}
	return RebaseCheckConflict, nil
}

// LocalBranchesInRange lists the local branches, other than the checked out
// one, whose commits lie in the range a rebase of source onto destination
// replays, which git rebase --update-refs moves with it.
func (g Git) LocalBranchesInRange(path, source, destination string) ([]string, error) {
	base, err := g.Run(path, "merge-base", source, destination)
	if err != nil {
		return nil, err
	}
	out, err := g.Run(path, "rev-list", base+".."+source)
	if err != nil {
		return nil, err
	}
	inRange := map[string]bool{}
	for hash := range strings.FieldsSeq(out) {
		inRange[hash] = true
	}
	refs, err := g.Refs(path)
	if err != nil {
		return nil, err
	}
	current, _ := g.Run(path, "symbolic-ref", "--quiet", "--short", "HEAD")
	var names []string
	for _, branch := range refs.Branches {
		if branch.Name != current && inRange[branch.Hash] {
			names = append(names, branch.Name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// ResetMode is how git reset moves the checked out branch and what it does
// with the index and the worktree.
type ResetMode string

const (
	// ResetSoft keeps the index and worktree, leaving their differences
	// staged.
	ResetSoft ResetMode = "soft"
	// ResetMixed keeps the worktree, unstaging the differences.
	ResetMixed ResetMode = "mixed"
	// ResetHard drops the changes from the index and worktree.
	ResetHard ResetMode = "hard"
)

// Reset moves the branch checked out at path to rev as mode chooses, which
// cannot be undone.
func (g Git) Reset(path, rev string, mode ResetMode) error {
	_, err := g.runFor(readTimeout, path, "reset", "--"+string(mode), rev)
	return err
}

// CherryPickOptions choose what a cherry-pick records. Parent selects which
// parent of a merge commit to replay, counting from one, and is zero for a
// commit with a single parent. Commit records the change as a commit, and
// AppendOrigin adds the picked commit to its message.
type CherryPickOptions struct {
	Commit, AppendOrigin bool
	Parent               int
}

// CherryPick applies rev to the branch checked out at path. A conflict stops
// it, leaving the conflicted files to resolve as git cherry-pick does.
func (g Git) CherryPick(path, rev string, o CherryPickOptions) error {
	args := []string{"cherry-pick", "--quiet"}
	if !o.Commit {
		args = append(args, "--no-commit")
	}
	if o.AppendOrigin && o.Commit {
		args = append(args, "-x")
	}
	if o.Parent > 0 {
		args = append(args, "-m", strconv.Itoa(o.Parent))
	}
	_, err := g.runFor(networkTimeout, path, append(args, rev)...)
	return err
}

// RevertOptions choose what a revert records. Parent selects which parent
// of a merge commit to revert relative to, counting from one, and Commit
// records the revert as a commit.
type RevertOptions struct {
	Commit bool
	Parent int
}

// Revert undoes rev in the branch checked out at path. A conflict stops it,
// leaving the conflicted files to resolve as git revert does.
func (g Git) Revert(path, rev string, o RevertOptions) error {
	args := []string{"revert", "--quiet"}
	if !o.Commit {
		args = append(args, "--no-commit")
	}
	if o.Parent > 0 {
		args = append(args, "-m", strconv.Itoa(o.Parent))
	}
	_, err := g.runFor(networkTimeout, path, append(args, rev)...)
	return err
}

// CreateBranch creates a local branch at start, without checking it out.
func (g Git) CreateBranch(path, branch, start string) error {
	_, err := g.Run(path, "branch", "--no-track", branch, start)
	return err
}

// FastForward moves a local branch to rev when that only adds commits. A
// branch checked out in a worktree moves by a fast-forward merge there,
// which also updates its files; any other moves alone.
func (g Git) FastForward(path, worktree, branch, rev string) error {
	if worktree != "" {
		_, err := g.Run(worktree, "merge", "--quiet", "--ff-only", "--no-autostash", rev)
		return err
	}
	from, err := g.Run(path, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	if err != nil {
		return err
	}
	to, err := g.Run(path, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return err
	}
	if _, err := g.Run(path, "merge-base", "--is-ancestor", from, to); err != nil {
		return ErrNotFastForward
	}
	_, err = g.Run(path, "update-ref", "-m", "fast-forward", "refs/heads/"+branch, to, from)
	return err
}

// SetUpstream makes a local branch track a remote branch, such as
// origin/main, or nothing when upstream is empty.
func (g Git) SetUpstream(path, branch, upstream string) error {
	args := []string{"branch", "--unset-upstream", branch}
	if upstream != "" {
		args = []string{"branch", "--set-upstream-to=" + upstream, branch}
	}
	_, err := g.Run(path, args...)
	return err
}

// RenameBranch renames a local branch, keeping it checked out in the
// worktrees that have it and refusing a name already taken.
func (g Git) RenameBranch(path, branch, name string) error {
	_, err := g.Run(path, "branch", "--move", branch, name)
	return err
}

// CreateTag tags rev, with an annotated tag holding message unless it is
// empty.
func (g Git) CreateTag(path, tag, rev, message string) error {
	if strings.TrimSpace(message) == "" {
		_, err := g.Run(path, "tag", tag, rev)
		return err
	}
	_, err := g.outputWith(readTimeout, path, []byte(message), "tag", "--annotate", "--cleanup=strip", "--file=-", tag, rev)
	return err
}

// StopTracking removes paths from the index while keeping them in the
// worktree.
func (g Git) StopTracking(top string, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	args := append([]string{"rm", "--cached", "--"}, paths...)
	_, err := g.Run(top, args...)
	return err
}

// AddToGitignore appends unique non-empty patterns to top/.gitignore,
// creating the file when it does not exist.
func (g Git) AddToGitignore(top string, patterns ...string) error {
	var clean []string
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p != "" && !slices.Contains(clean, p) {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return nil
	}
	file := g.join(top, ".gitignore")
	existing, err := g.readFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	have := map[string]bool{}
	for line := range strings.Lines(string(existing)) {
		have[strings.TrimRight(line, "\r\n")] = true
	}
	var add []string
	for _, p := range clean {
		if !have[p] {
			add = append(add, p)
		}
	}
	if len(add) == 0 {
		return nil
	}
	var b strings.Builder
	b.Write(existing)
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		b.WriteByte('\n')
	}
	for _, p := range add {
		b.WriteString(p)
		b.WriteByte('\n')
	}
	return g.writeFile(file, []byte(b.String()), 0o644)
}

// CheckPatch tests whether patch applies cleanly to top without modifying
// the index or worktree.
func (g Git) CheckPatch(top string, patch []byte, threeWay bool) error {
	if len(bytes.TrimSpace(patch)) == 0 {
		return errors.New("empty patch")
	}
	args := []string{"apply", "--check"}
	if threeWay {
		args = append(args, "--3way")
	}
	_, err := g.outputWith(readTimeout, top, patch, args...)
	return err
}

// ApplyPatch applies patch to top, optionally using a 3-way merge.
func (g Git) ApplyPatch(top string, patch []byte, threeWay bool) error {
	if len(bytes.TrimSpace(patch)) == 0 {
		return errors.New("empty patch")
	}
	args := []string{"apply"}
	if threeWay {
		args = append(args, "--3way")
	}
	_, err := g.outputWith(readTimeout, top, patch, args...)
	return err
}

// CommitTemplate reads the repository's configured commit.template file,
// returning empty text when none is configured or the file cannot be read.
func (g Git) CommitTemplate(path string) (string, error) {
	tmpl, err := g.Run(path, "config", "--path", "--get", "commit.template")
	if err != nil || tmpl == "" {
		return "", nil
	}
	if goos := g.os(); !host.IsAbs(goos, tmpl) {
		if top, err := g.Top(path); err == nil && top != "" {
			tmpl = host.Join(goos, top, tmpl)
		} else {
			tmpl = host.Join(goos, path, tmpl)
		}
	}
	data, err := g.readFile(tmpl)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
}

// PruneWorktrees removes stale administrative worktree metadata.
func (g Git) PruneWorktrees(path string) error {
	_, err := g.Run(path, "worktree", "prune")
	return err
}

// LockWorktree locks the linked worktree at dir against pruning or removal.
func (g Git) LockWorktree(path, dir string) error {
	_, err := g.Run(path, "worktree", "lock", dir)
	return err
}

// UnlockWorktree unlocks the linked worktree at dir.
func (g Git) UnlockWorktree(path, dir string) error {
	_, err := g.Run(path, "worktree", "unlock", dir)
	return err
}

// RemoveWorktree removes the linked worktree at dir, forcing when force is set.
func (g Git) RemoveWorktree(path, dir string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, dir)
	_, err := g.Run(path, args...)
	return err
}

// PruneRemote removes stale remote-tracking branches for remote.
func (g Git) PruneRemote(path, remote string) error {
	return g.network(path, "remote", "prune", remote)
}

// FetchTags fetches all tags from all remotes.
func (g Git) FetchTags(path string) error {
	return g.network(path, "fetch", "--all", "--tags", "--quiet")
}

// ClearStashes drops all stashes in the repository.
func (g Git) ClearStashes(path string) error {
	_, err := g.Run(path, "stash", "clear")
	return err
}

// StashBranch creates and checks out branch from stash hash and drops the stash.
func (g Git) StashBranch(path, branch, hash string) error {
	stashes, err := g.Stashes(path)
	if err != nil {
		return err
	}
	ref := hash
	for _, s := range stashes {
		if s.Hash == hash {
			ref = s.Name
			break
		}
	}
	_, err = g.Run(path, "stash", "branch", branch, ref)
	return err
}

// SaveStagedStash saves only staged changes to a new stash.
func (g Git) SaveStagedStash(path, message string) error {
	before, _ := g.Run(path, "rev-parse", "--verify", "--quiet", "refs/stash")
	args := []string{"stash", "push", "--staged", "--quiet"}
	if message != "" {
		args = append(args, "--message", message)
	}
	if _, err := g.Run(path, args...); err != nil {
		return err
	}
	if after, _ := g.Run(path, "rev-parse", "--verify", "--quiet", "refs/stash"); after == before {
		return ErrNothingToStash
	}
	return nil
}

// ApplyStashFile restores a single file from stash hash into the working tree.
func (g Git) ApplyStashFile(path, hash string, f FileChange) error {
	top, err := g.Top(path)
	if err != nil {
		return err
	}
	rev := hash
	if f.Commit != "" {
		rev = f.Commit
	}
	if f.Status == 'D' {
		_, err = g.Run(top, "--literal-pathspecs", "rm", "--force", "--ignore-unmatch", "--quiet", "--", f.Path)
		return err
	}
	data, err := g.FileAt(top, rev, f.Path)
	if err != nil {
		return err
	}
	full := g.join(top, f.Path)
	if err := g.mkdirAll(host.Dir(g.os(), full)); err != nil {
		return err
	}
	return g.writeFile(full, data, 0o644)
}

// WorktreeDiff returns a unified diff patch for unstaged or staged changes,
// optionally restricted to paths.
func (g Git) WorktreeDiff(top string, staged bool, paths ...string) ([]byte, error) {
	args := []string{"--literal-pathspecs", "diff"}
	if staged {
		args = append(args, "--cached")
	}
	args = append(args, "--")
	args = append(args, paths...)
	return g.output(readTimeout, top, args...)
}

// CommitFileDiff returns the unified diff patch for file in commit hash.
func (g Git) CommitFileDiff(path, hash, file string) ([]byte, error) {
	return g.output(readTimeout, path, "--literal-pathspecs", "diff-tree", "-p", "--root", "--no-commit-id", hash, "--", file)
}

// CommitsPatch returns concatenated format-patch output for hashes (oldest first).
func (g Git) CommitsPatch(path string, hashes []string) ([]byte, error) {
	var buf bytes.Buffer
	for i, h := range hashes {
		data, err := g.CommitPatch(path, h)
		if err != nil {
			return nil, err
		}
		if i > 0 && buf.Len() > 0 && !bytes.HasSuffix(buf.Bytes(), []byte("\n")) {
			buf.WriteByte('\n')
		}
		buf.Write(data)
	}
	return buf.Bytes(), nil
}

// AmendMessage rewrites HEAD's commit message without changing staged files.
func (g Git) AmendMessage(path, message string) error {
	_, err := g.outputWith(readTimeout, path, []byte(message), "commit", "--amend", "--only", "-F", "-")
	return err
}
