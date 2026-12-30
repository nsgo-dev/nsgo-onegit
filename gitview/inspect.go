package gitview

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var blameOffsetsPool = sync.Pool{
	New: func() any { s := make([]int, 0, 512); return &s },
}

// commitFormat is the pretty format parseCommits reads: hash, short hash,
// parents, decorations, author, author email, author date, committer,
// committer email, commit date, co-authors, subject and body.
const commitFormat = "%H%x1f%h%x1f%P%x1f%D%x1f%an%x1f%ae%x1f%aI%x1f%cn%x1f%ce%x1f%cI%x1f%(trailers:key=Co-authored-by,valueonly,unfold,separator=%x1e)%x1f%s%x1f%b"

// Reflog reads the commits the repository containing path's reflogs name,
// newest first and without repeats, so commits no ref reaches still show.
func (g Git) Reflog(path string) ([]Commit, error) {
	out, err := g.outputString(historyTimeout, path, "--no-optional-locks", "log", "-g", "--all", "-z",
		"--pretty=format:"+commitFormat)
	if err != nil {
		return nil, err
	}
	return uniqueCommits(parseCommits(out)), nil
}

// FileHistory reads the commits, newest first, that changed file in the
// history of the checked out branch, following renames.
func (g Git) FileHistory(path, file string) ([]Commit, error) {
	out, err := g.outputString(historyTimeout, path, "--no-optional-locks", "log", "--follow", "--date-order", "-z",
		"--pretty=format:"+commitFormat, "--", file)
	if err != nil {
		return nil, err
	}
	return parseCommits(out), nil
}

// FolderHistory reads the commits, newest first, that changed any file under
// dir in the history of the checked out branch.
func (g Git) FolderHistory(path, dir string) ([]Commit, error) {
	out, err := g.outputString(historyTimeout, path, "--no-optional-locks", "log", "--date-order", "-z",
		"--pretty=format:"+commitFormat, "--", dir)
	if err != nil {
		return nil, err
	}
	return parseCommits(out), nil
}

// SearchType is what a commit search matches.
type SearchType int

const (
	SearchAll SearchType = iota
	SearchMessage
	SearchAuthor
	SearchPath
	SearchContent
)

// SearchScope is where a commit search looks.
type SearchScope int

const (
	SearchRepository SearchScope = iota
	SearchCurrentBranch
)

// SearchOptions choose what a commit search matches and where it looks.
type SearchOptions struct {
	Type  SearchType
	Scope SearchScope
	Query string
}

// SearchCommits reads the commits whose message, author, changed paths or
// changed content contain the query, ignoring case. The repository scope
// covers every branch, remote branch and tag; the current branch scope
// covers the checked out branch's history.
func (g Git) SearchCommits(path string, o SearchOptions) ([]Commit, error) {
	query := strings.TrimSpace(o.Query)
	if query == "" {
		return nil, nil
	}
	types := []SearchType{SearchMessage, SearchAuthor, SearchPath, SearchContent}
	if o.Type != SearchAll {
		types = []SearchType{o.Type}
	}
	seen := map[string]bool{}
	var commits []Commit
	for _, typ := range types {
		found, err := g.searchCommits(path, o.Scope, typ, query)
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if !seen[c.Hash] {
				seen[c.Hash] = true
				commits = append(commits, c)
			}
		}
	}
	slices.SortStableFunc(commits, func(a, b Commit) int { return b.CommitDate.Compare(a.CommitDate) })
	return commits, nil
}

func (g Git) searchCommits(path string, scope SearchScope, typ SearchType, query string) ([]Commit, error) {
	args := []string{"--no-optional-locks", "log", "--date-order", "-z", "--pretty=format:" + commitFormat}
	if scope == SearchRepository {
		args = append(args, "--all")
	}
	escaped := regexp.QuoteMeta(query)
	switch typ {
	case SearchMessage:
		args = append(args, "--regexp-ignore-case", "--grep="+escaped)
	case SearchAuthor:
		args = append(args, "--regexp-ignore-case", "--author="+escaped)
	case SearchPath:
		args = append(args, "--", "*"+query+"*")
	case SearchContent:
		args = append(args, "--regexp-ignore-case", "-G"+escaped)
	default:
		return nil, nil
	}
	out, err := g.outputString(historyTimeout, path, args...)
	if err != nil {
		return nil, err
	}
	return parseCommits(out), nil
}

func uniqueCommits(commits []Commit) []Commit {
	seen := make(map[string]bool, len(commits))
	out := commits[:0]
	for _, c := range commits {
		if !seen[c.Hash] {
			seen[c.Hash] = true
			out = append(out, c)
		}
	}
	return out
}

// BlameLine is one line of a file's blame: the commit that last changed it
// and the line's text.
type BlameLine struct {
	Hash, Short         string
	Author, AuthorEmail string
	Date                time.Time
	Text                string
}

var (
	blamePrefixAuthor     = []byte("author ")
	blamePrefixAuthorMail = []byte("author-mail ")
	blamePrefixAuthorTime = []byte("author-time ")
)

// indexBlameTabLine finds the index of the '\t' that starts the source line
// terminating a porcelain blame entry (at byte 0 or immediately after '\n').
// Scanning for '\t' via bytes.IndexByte avoids false hits on every header '\n'.
func indexBlameTabLine(b []byte) int {
	if len(b) == 0 {
		return -1
	}
	if b[0] == '\t' {
		return 0
	}
	off := 1
	for off < len(b) {
		idx := bytes.IndexByte(b[off:], '\t')
		if idx < 0 {
			return -1
		}
		pos := off + idx
		if b[pos-1] == '\n' {
			return pos
		}
		off = pos + 1
	}
	return -1
}

// Blame attributes each line of file, relative to the worktree at path, to
// the commit that last changed it. An empty rev blames the worktree's
// version; otherwise rev names the commit to blame.
func (g Git) Blame(path, rev, file string) ([]BlameLine, error) {
	var argBuf [6]string
	args := append(argBuf[:0], "--no-optional-locks", "blame", "--line-porcelain")
	if rev != "" {
		args = append(args, rev)
	}
	args = append(args, "--", file)
	out, release, err := g.outputBuf(readTimeout, path, args...)
	if err != nil {
		return nil, err
	}
	defer release()
	return parseBlame(out), nil
}

func parseBlame(out []byte) []BlameLine {
	if len(out) == 0 {
		return nil
	}
	type cachedCommit struct {
		hash, short, author, email string
		hasAuthor, hasEmail        bool
		hasDate                    bool
		complete                   bool
		rawTime                    int64
		date                       time.Time
		template                   BlameLine
	}
	// Estimate line count from porcelain output size instead of doing a full
	// upfront scan of the buffer.
	est := max(16, len(out)/320)
	lines := make([]BlameLine, 0, est)
	// Pack all source line payloads into a single string to avoid one heap
	// allocation per line while dropping the much larger porcelain metadata.
	var textBuf strings.Builder
	textBuf.Grow(est * 40)
	offsetsPtr := blameOffsetsPool.Get().(*[]int)
	textOffsets := (*offsetsPtr)[:0]
	textOffsets = append(textOffsets, 0)
	defer func() {
		if cap(textOffsets) <= 1<<17 {
			*offsetsPtr = textOffsets[:0]
			blameOffsetsPool.Put(offsetsPtr)
		}
	}()
	commits := make(map[string]int, min(est, 64))
	commitSlab := make([]cachedCommit, 0, min(est, 64))
	// Direct-mapped stack cache for 40-char SHA-1 headers (idx+1; 0 = empty),
	// verified with exact stringEqualBytes before hitting, avoiding repeated
	// map lookups when commits recur across lines.
	var hashCache [256]int32
	seenAuthors := make(map[string]string, 16)
	seenEmails := make(map[string]string, 16)
	var current BlameLine
	curIdx := -1
	rem := out
	for len(rem) > 0 {
		var line []byte
		if nl := bytes.IndexByte(rem, '\n'); nl >= 0 {
			line, rem = rem[:nl], rem[nl+1:]
		} else {
			line, rem = rem, nil
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if len(line) == 0 {
			continue
		}
		c0 := line[0]
		if c0 == '\t' {
			textBuf.Write(line[1:])
			textOffsets = append(textOffsets, textBuf.Len())
			lines = append(lines, current)
			if curIdx >= 0 {
				c := &commitSlab[curIdx]
				if !c.complete && c.hasAuthor && c.hasEmail && c.hasDate {
					c.complete = true
					c.template = BlameLine{
						Hash:        c.hash,
						Short:       c.short,
						Author:      c.author,
						AuthorEmail: c.email,
						Date:        c.date,
					}
				}
			}
			continue
		}
		if c0 == 'a' {
			switch {
			case bytes.HasPrefix(line, blamePrefixAuthor):
				val := line[len(blamePrefixAuthor):]
				if curIdx >= 0 && commitSlab[curIdx].hasAuthor && stringEqualBytes(commitSlab[curIdx].author, val) {
					current.Author = commitSlab[curIdx].author
				} else {
					s, ok := seenAuthors[string(val)]
					if !ok {
						s = string(val)
						seenAuthors[s] = s
					}
					current.Author = s
					if curIdx >= 0 && !commitSlab[curIdx].hasAuthor {
						commitSlab[curIdx].author = s
						commitSlab[curIdx].hasAuthor = true
					}
				}
				continue
			case bytes.HasPrefix(line, blamePrefixAuthorMail):
				val := bytes.Trim(line[len(blamePrefixAuthorMail):], "<>")
				if curIdx >= 0 && commitSlab[curIdx].hasEmail && stringEqualBytes(commitSlab[curIdx].email, val) {
					current.AuthorEmail = commitSlab[curIdx].email
				} else {
					s, ok := seenEmails[string(val)]
					if !ok {
						s = string(val)
						seenEmails[s] = s
					}
					current.AuthorEmail = s
					if curIdx >= 0 && !commitSlab[curIdx].hasEmail {
						commitSlab[curIdx].email = s
						commitSlab[curIdx].hasEmail = true
					}
				}
				continue
			case bytes.HasPrefix(line, blamePrefixAuthorTime):
				if n, err := strconv.ParseInt(string(line[len(blamePrefixAuthorTime):]), 10, 64); err == nil {
					if curIdx >= 0 && commitSlab[curIdx].hasDate && commitSlab[curIdx].rawTime == n {
						current.Date = commitSlab[curIdx].date
					} else {
						t := time.Unix(n, 0)
						current.Date = t
						if curIdx >= 0 && !commitSlab[curIdx].hasDate {
							commitSlab[curIdx].hasDate = true
							commitSlab[curIdx].rawTime = n
							commitSlab[curIdx].date = t
						}
					}
				}
				continue
			}
		}
		// Reject common non-hash header prefixes in one byte check before
		// scanning for a commit hash header line.
		if !((c0 >= '0' && c0 <= '9') || (c0 >= 'a' && c0 <= 'f') || c0 == ' ') {
			continue
		}
		foundIdx := -1
		if curIdx >= 0 && len(line) >= len(commitSlab[curIdx].hash)+6 && line[len(commitSlab[curIdx].hash)] == ' ' && stringEqualBytes(commitSlab[curIdx].hash, line[:len(commitSlab[curIdx].hash)]) {
			foundIdx = curIdx
		} else if len(line) >= 46 && line[40] == ' ' {
			slot := uint8(line[37]*31 + line[38]*17 + line[39])
			if ci := hashCache[slot] - 1; ci >= 0 && stringEqualBytes(commitSlab[ci].hash, line[:40]) {
				foundIdx = int(ci)
			} else if idx, ok := commits[string(line[:40])]; ok {
				foundIdx = idx
				hashCache[slot] = int32(idx + 1)
			} else if hashBytes, ok := blameHeaderHash(line); ok {
				h := string(hashBytes)
				foundIdx = len(commitSlab)
				commitSlab = append(commitSlab, cachedCommit{hash: h, short: shortHash(h)})
				commits[h] = foundIdx
				hashCache[slot] = int32(foundIdx + 1)
			}
		} else if hashBytes, ok := blameHeaderHash(line); ok {
			if idx, exists := commits[string(hashBytes)]; exists {
				foundIdx = idx
			} else {
				h := string(hashBytes)
				foundIdx = len(commitSlab)
				commitSlab = append(commitSlab, cachedCommit{hash: h, short: shortHash(h)})
				commits[h] = foundIdx
			}
		}
		if foundIdx >= 0 {
			curIdx = foundIdx
			c := &commitSlab[curIdx]
			if c.complete {
				// Fast path: metadata for this commit is already cached, so
				// skip directly to the '\t' source line terminating this block.
				current = c.template
				tabPos := indexBlameTabLine(rem)
				if tabPos < 0 {
					continue
				}
				rem = rem[tabPos+1:]
				var src []byte
				if nl := bytes.IndexByte(rem, '\n'); nl >= 0 {
					src, rem = rem[:nl], rem[nl+1:]
				} else {
					src, rem = rem, nil
				}
				if len(src) > 0 && src[len(src)-1] == '\r' {
					src = src[:len(src)-1]
				}
				textBuf.Write(src)
				textOffsets = append(textOffsets, textBuf.Len())
				lines = append(lines, c.template)
				continue
			}
			current = BlameLine{Hash: c.hash, Short: c.short}
		}
	}
	allText := textBuf.String()
	for i := range lines {
		lines[i].Text = allText[textOffsets[i]:textOffsets[i+1]]
	}
	return lines
}

func stringEqualBytes(s string, b []byte) bool {
	return len(s) == len(b) && string(b) == s
}

// blameHeaderHash extracts the first whitespace-separated field when line has
// at least 4 fields and the first field is a valid commit hash.
func blameHeaderHash(line []byte) ([]byte, bool) {
	n := len(line)
	// Fast path for standard 40-char SHA-1 porcelain headers: "<40hex> <orig> <final> <count>".
	if n >= 46 && line[40] == ' ' {
		first := line[:40]
		if isHashBytes(first) {
			fields := 1
			i := 41
			for i < n {
				for i < n && (line[i] == ' ' || line[i] == '\t') {
					i++
				}
				if i == n {
					break
				}
				fields++
				if fields >= 4 {
					return first, true
				}
				for i < n && line[i] != ' ' && line[i] != '\t' {
					i++
				}
			}
		}
		return nil, false
	}
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	start := i
	for i < n && line[i] != ' ' && line[i] != '\t' {
		i++
	}
	first := line[start:i]
	if !isHashBytes(first) {
		return nil, false
	}
	fields := 1
	for i < n {
		for i < n && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i == n {
			break
		}
		fields++
		if fields >= 4 {
			return first, true
		}
		for i < n && line[i] != ' ' && line[i] != '\t' {
			i++
		}
	}
	return nil, false
}

func isHashBytes(b []byte) bool {
	if len(b) < 7 || len(b) > 64 {
		return false
	}
	for _, c := range b {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func isHash(s string) bool {
	if len(s) < 7 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func shortHash(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}

// DiffBetween lists the files from and to differ in, sorted by path, or
// those from differs in from the worktree when to is empty, untracked files
// included.
func (g Git) DiffBetween(path, from, to string) (Changes, error) {
	top, err := g.Top(path)
	if err != nil {
		return Changes{}, err
	}
	if to == "" {
		return g.diffWorktree(top, from)
	}
	changes := Changes{Top: top, From: from, To: to}
	if changes.Files, err = g.diffFiles(top, "diff", from, to); err != nil {
		return Changes{}, err
	}
	slices.SortFunc(changes.Files, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	return changes, nil
}

// diffWorktree lists the files the worktree at top differs in from commit,
// including untracked files as additions.
func (g Git) diffWorktree(top, commit string) (Changes, error) {
	changes := Changes{Top: top, From: commit}
	files, err := g.diffFiles(top, "diff", commit)
	if err != nil {
		return Changes{}, err
	}
	untracked, err := g.untracked(top)
	if err != nil {
		return Changes{}, err
	}
	changes.Files = g.withUntracked(changes, files, untracked)
	slices.SortFunc(changes.Files, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	return changes, nil
}
