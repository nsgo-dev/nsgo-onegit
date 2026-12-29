package gitstats

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-onegit/gitview/host"
)

const (
	defaultStatsTimeout     = 60 * time.Second
	defaultBenchmarkTimeout = 60 * time.Second
	fieldSep                = "\x1f"
	recordSep               = '\x1e'
)

// Options configures repository statistics collection via git log.
type Options struct {
	// MaxCommits limits the number of commits read (0 means unlimited).
	MaxCommits int
	// Since restricts statistics to commits made on or after this instant.
	Since time.Time
	// Ref selects the commit range or ref to inspect (e.g. "HEAD", "main",
	// "v1.0..HEAD", or "--all"). Empty defaults to HEAD.
	Ref string
	// ExcludeMerges omits merge commits when true.
	ExcludeMerges bool
	// Timeout bounds the git command when ctx has no deadline (default 60s).
	Timeout time.Duration
	// Host runs git; nil runs it on the local machine.
	Host host.Host
}

// AuthorStat aggregates commit volume for one author.
type AuthorStat struct {
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	Commits    int     `json:"commits"`
	Percentage float64 `json:"percentage"`
}

// MonthStat aggregates commit volume for a single calendar month ("YYYY-MM").
type MonthStat struct {
	Month   string `json:"month"`
	Commits int    `json:"commits"`
}

// RepoStats holds aggregated commit statistics for a Git repository.
type RepoStats struct {
	TotalCommits int          `json:"totalCommits"`
	TotalAuthors int          `json:"totalAuthors"`
	FirstCommit  time.Time    `json:"firstCommit"`
	LastCommit   time.Time    `json:"lastCommit"`
	Authors      []AuthorStat `json:"authors"`
	ByWeekday    [7]int       `json:"byWeekday"` // 0=Sunday .. 6=Saturday
	ByHour       [24]int      `json:"byHour"`    // 0..23 in commit author's timezone
	ByMonth      []MonthStat  `json:"byMonth"`   // chronological YYYY-MM
}

// BenchmarkResult records timing measurements for core local Git commands,
// matching Fork's Repository Benchmark.
type BenchmarkResult struct {
	StatusDuration     time.Duration `json:"statusDuration"`
	RevListDuration    time.Duration `json:"revListDuration"`
	ForEachRefDuration time.Duration `json:"forEachRefDuration"`
	TotalDuration      time.Duration `json:"totalDuration"`
	CommitCount        int           `json:"commitCount"`
	RefCount           int           `json:"refCount"`
}

// Collect runs git log in repoPath with a clean Git environment and aggregates
// repository commit statistics. An empty repository with no commits yet returns
// a zero RepoStats and a nil error.
func Collect(ctx context.Context, repoPath string, opts Options) (RepoStats, error) {
	if strings.TrimSpace(repoPath) == "" {
		return RepoStats{}, errors.New("repository path is empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		timeout := opts.Timeout
		if timeout <= 0 {
			timeout = defaultStatsTimeout
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	args := buildLogArgs(repoPath, opts)
	// The log streams into the parser rather than buffering whole.
	pr, pw := io.Pipe()
	var stderr bytes.Buffer
	done := make(chan error, 1)
	go func() {
		err := host.Run(ctx, opts.Host, host.Command{Name: "git", Args: args, Env: gitEnv, Stdout: pw, Stderr: &stderr})
		pw.Close()
		done <- err
	}()
	stats, parseErr := ParseLogReader(pr)
	io.Copy(io.Discard, pr)
	if waitErr := <-done; waitErr != nil {
		if ctx.Err() != nil {
			return RepoStats{}, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if isEmptyRepoError(msg) {
			return RepoStats{}, nil
		}
		if msg != "" {
			return RepoStats{}, errors.New(msg)
		}
		return RepoStats{}, waitErr
	}
	if parseErr != nil {
		return RepoStats{}, parseErr
	}
	return stats, nil
}

func buildLogArgs(repoPath string, opts Options) []string {
	args := []string{"-C", repoPath, "log", "--format=%aN%x1f%aE%x1f%aI%x1e"}
	if opts.MaxCommits > 0 {
		args = append(args, "-n", strconv.Itoa(opts.MaxCommits))
	}
	if !opts.Since.IsZero() {
		args = append(args, "--since="+opts.Since.Format(time.RFC3339))
	}
	if opts.ExcludeMerges {
		args = append(args, "--no-merges")
	}
	if ref := strings.TrimSpace(opts.Ref); ref != "" {
		args = append(args, ref)
	}
	args = append(args, "--")
	return args
}

func isEmptyRepoError(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "does not have any commits yet") ||
		strings.Contains(lower, "bad default revision")
}

type authorAccum struct {
	name       string
	email      string
	lowerName  string
	lowerEmail string
	commits    int
}

type logAggregator struct {
	stats          RepoStats
	authors        map[string]*authorAccum
	months         map[uint32]int
	keyBuf         []byte
	lastRawAuthor  []byte
	lastAuthor     *authorAccum
	lastRawTime    []byte
	lastTime       time.Time
	hasLastTime    bool
	hasLastMonth   bool
	lastMonthKey   uint32
	lastMonthCount int
	hasFirst       bool
}

func newLogAggregator() logAggregator {
	return logAggregator{
		authors:       make(map[string]*authorAccum, 16),
		months:        make(map[uint32]int, 16),
		keyBuf:        make([]byte, 0, 64),
		lastRawAuthor: make([]byte, 0, 64),
		lastRawTime:   make([]byte, 0, 32),
	}
}

var statsReaderPool = sync.Pool{
	New: func() any {
		return bufio.NewReaderSize(nil, 32*1024)
	},
}

func (a *logAggregator) addRecord(rec []byte) error {
	for len(rec) > 0 && rec[len(rec)-1] == recordSep {
		rec = rec[:len(rec)-1]
	}
	for len(rec) > 0 && (rec[0] == '\r' || rec[0] == '\n') {
		rec = rec[1:]
	}
	if len(rec) == 0 {
		return nil
	}
	sep1 := bytes.IndexByte(rec, '\x1f')
	if sep1 < 0 {
		return fmt.Errorf("malformed git log record: %q", string(rec))
	}
	rest := rec[sep1+1:]
	sep2 := bytes.IndexByte(rest, '\x1f')
	if sep2 < 0 {
		return fmt.Errorf("malformed git log record: %q", string(rec))
	}
	nameBytes := bytes.TrimSpace(rec[:sep1])
	emailBytes := bytes.TrimSpace(rest[:sep2])
	timeBytes := rest[sep2+1:]
	if sep3 := bytes.IndexByte(timeBytes, '\x1f'); sep3 >= 0 {
		timeBytes = timeBytes[:sep3]
	}
	timeBytes = bytes.TrimSpace(timeBytes)

	var ts time.Time
	if a.hasLastTime && bytes.Equal(timeBytes, a.lastRawTime) {
		ts = a.lastTime
	} else {
		if err := ts.UnmarshalText(timeBytes); err != nil {
			return fmt.Errorf("parse commit timestamp %q: %w", string(timeBytes), err)
		}
		a.hasLastTime = true
		a.lastTime = ts
		a.lastRawTime = append(a.lastRawTime[:0], timeBytes...)
	}

	a.stats.TotalCommits++
	if !a.hasFirst {
		a.hasFirst = true
		a.stats.FirstCommit = ts
		a.stats.LastCommit = ts
	} else {
		if ts.Before(a.stats.FirstCommit) {
			a.stats.FirstCommit = ts
		}
		if ts.After(a.stats.LastCommit) {
			a.stats.LastCommit = ts
		}
	}

	a.stats.ByWeekday[ts.Weekday()]++
	a.stats.ByHour[ts.Hour()]++
	year, month, _ := ts.Date()
	mk := uint32(year)*12 + uint32(month-1)
	if a.hasLastMonth && mk == a.lastMonthKey {
		a.lastMonthCount++
	} else {
		if a.hasLastMonth {
			a.months[a.lastMonthKey] += a.lastMonthCount
		}
		a.hasLastMonth = true
		a.lastMonthKey = mk
		a.lastMonthCount = 1
	}

	keySrc := emailBytes
	if len(keySrc) == 0 {
		keySrc = nameBytes
	}
	if a.lastAuthor != nil && bytes.Equal(keySrc, a.lastRawAuthor) {
		acc := a.lastAuthor
		if acc.name == "" && len(nameBytes) > 0 {
			acc.name = string(nameBytes)
			acc.lowerName = strings.ToLower(acc.name)
		}
		acc.commits++
		return nil
	}
	// Fast path: most Git author emails are already lowercase, so check the
	// map directly before copying and lowercasing into keyBuf.
	acc, ok := a.authors[string(keySrc)]
	if !ok {
		a.keyBuf = a.keyBuf[:0]
		ascii := true
		for _, c := range keySrc {
			if c >= 0x80 {
				ascii = false
				break
			}
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			a.keyBuf = append(a.keyBuf, c)
		}
		if ascii {
			acc, ok = a.authors[string(a.keyBuf)]
			if !ok {
				name := string(nameBytes)
				email := string(emailBytes)
				acc = &authorAccum{
					name:       name,
					email:      email,
					lowerName:  strings.ToLower(name),
					lowerEmail: strings.ToLower(email),
				}
				a.authors[string(a.keyBuf)] = acc
			}
		} else {
			key := strings.ToLower(string(keySrc))
			acc, ok = a.authors[key]
			if !ok {
				name := string(nameBytes)
				email := string(emailBytes)
				acc = &authorAccum{
					name:       name,
					email:      email,
					lowerName:  strings.ToLower(name),
					lowerEmail: strings.ToLower(email),
				}
				a.authors[key] = acc
			}
		}
	}
	if ok && acc.name == "" && len(nameBytes) > 0 {
		acc.name = string(nameBytes)
		acc.lowerName = strings.ToLower(acc.name)
	}
	acc.commits++
	a.lastAuthor = acc
	a.lastRawAuthor = append(a.lastRawAuthor[:0], keySrc...)
	return nil
}

func (a *logAggregator) finish() RepoStats {
	if a.stats.TotalCommits == 0 {
		return a.stats
	}
	if a.hasLastMonth {
		a.months[a.lastMonthKey] += a.lastMonthCount
		a.hasLastMonth = false
		a.lastMonthCount = 0
	}
	a.stats.TotalAuthors = len(a.authors)
	accs := make([]*authorAccum, 0, len(a.authors))
	for _, acc := range a.authors {
		accs = append(accs, acc)
	}
	slices.SortFunc(accs, func(x, y *authorAccum) int {
		if x.commits != y.commits {
			if x.commits > y.commits {
				return -1
			}
			return 1
		}
		if c := strings.Compare(x.lowerName, y.lowerName); c != 0 {
			return c
		}
		return strings.Compare(x.lowerEmail, y.lowerEmail)
	})
	a.stats.Authors = make([]AuthorStat, len(accs))
	total := float64(a.stats.TotalCommits)
	for i, acc := range accs {
		a.stats.Authors[i] = AuthorStat{
			Name:       acc.name,
			Email:      acc.email,
			Commits:    acc.commits,
			Percentage: float64(acc.commits) * 100 / total,
		}
	}

	type monthEntry struct {
		key   uint32
		count int
	}
	entries := make([]monthEntry, 0, len(a.months))
	for k, c := range a.months {
		entries = append(entries, monthEntry{key: k, count: c})
	}
	slices.SortFunc(entries, func(x, y monthEntry) int {
		if x.key < y.key {
			return -1
		}
		if x.key > y.key {
			return 1
		}
		return 0
	})
	a.stats.ByMonth = make([]MonthStat, len(entries))
	var monthSlab strings.Builder
	monthSlab.Grow(len(entries) * 7)
	var mBuf [7]byte
	for _, e := range entries {
		year := int(e.key / 12)
		month := int(e.key%12) + 1
		if year >= 0 && year <= 9999 {
			mBuf[0] = byte('0' + year/1000)
			mBuf[1] = byte('0' + (year/100)%10)
			mBuf[2] = byte('0' + (year/10)%10)
			mBuf[3] = byte('0' + year%10)
			mBuf[4] = '-'
			mBuf[5] = byte('0' + month/10)
			mBuf[6] = byte('0' + month%10)
			monthSlab.Write(mBuf[:])
		} else {
			fmt.Fprintf(&monthSlab, "%04d-%02d", year, month)
		}
	}
	monthsStr := monthSlab.String()
	off := 0
	for i, e := range entries {
		year := int(e.key / 12)
		n := 7
		if year < 0 || year > 9999 {
			n = len(fmt.Sprintf("%04d-%02d", year, int(e.key%12)+1))
		}
		a.stats.ByMonth[i] = MonthStat{
			Month:   monthsStr[off : off+n],
			Commits: e.count,
		}
		off += n
	}
	return a.stats
}

// ParseLog parses git log output formatted with "%aN%x1f%aE%x1f%aI%x1e" into
// aggregated RepoStats.
func ParseLog(data []byte) (RepoStats, error) {
	if len(data) == 0 {
		return RepoStats{}, nil
	}
	agg := newLogAggregator()
	rem := data
	for len(rem) > 0 {
		var rec []byte
		if idx := bytes.IndexByte(rem, recordSep); idx >= 0 {
			rec, rem = rem[:idx], rem[idx+1:]
		} else {
			rec, rem = rem, nil
		}
		if err := agg.addRecord(rec); err != nil {
			return RepoStats{}, err
		}
	}
	return agg.finish(), nil
}

// ParseLogReader streams git log output formatted with "%aN%x1f%aE%x1f%aI%x1e"
// and aggregates it into RepoStats.
func ParseLogReader(r io.Reader) (RepoStats, error) {
	agg := newLogAggregator()
	br := statsReaderPool.Get().(*bufio.Reader)
	br.Reset(r)
	defer func() {
		br.Reset(nil)
		statsReaderPool.Put(br)
	}()
	var scratch []byte
	for {
		rec, err := br.ReadSlice(recordSep)
		if errors.Is(err, bufio.ErrBufferFull) {
			scratch = append(scratch[:0], rec...)
			for errors.Is(err, bufio.ErrBufferFull) {
				rec, err = br.ReadSlice(recordSep)
				scratch = append(scratch, rec...)
			}
			rec = scratch
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return RepoStats{}, fmt.Errorf("read git log: %w", err)
		}
		if addErr := agg.addRecord(rec); addErr != nil {
			return RepoStats{}, addErr
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	return agg.finish(), nil
}

// Benchmark measures local Git operation latencies (status, rev-list count,
// and for-each-ref) for repoPath on opts.Host. Only Host and Timeout apply.
func Benchmark(ctx context.Context, repoPath string, opts Options) (BenchmarkResult, error) {
	if strings.TrimSpace(repoPath) == "" {
		return BenchmarkResult{}, errors.New("repository path is empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		timeout := opts.Timeout
		if timeout <= 0 {
			timeout = defaultBenchmarkTimeout
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	h := opts.Host
	var res BenchmarkResult

	start := time.Now()
	if _, err := runGit(ctx, h, "-C", repoPath, "status", "--porcelain=v1"); err != nil {
		return BenchmarkResult{}, err
	}
	res.StatusDuration = time.Since(start)

	start = time.Now()
	revOut, err := runGit(ctx, h, "-C", repoPath, "rev-list", "--count", "--all")
	if err != nil {
		return BenchmarkResult{}, err
	}
	res.RevListDuration = time.Since(start)
	if n, convErr := strconv.Atoi(strings.TrimSpace(string(revOut))); convErr == nil {
		res.CommitCount = n
	}

	start = time.Now()
	refOut, err := runGit(ctx, h, "-C", repoPath, "for-each-ref", "--format=%(refname)")
	if err != nil {
		return BenchmarkResult{}, err
	}
	res.ForEachRefDuration = time.Since(start)
	rem := refOut
	for len(rem) > 0 {
		var line []byte
		if idx := bytes.IndexByte(rem, '\n'); idx >= 0 {
			line, rem = rem[:idx], rem[idx+1:]
		} else {
			line, rem = rem, nil
		}
		if len(bytes.TrimSpace(line)) > 0 {
			res.RefCount++
		}
	}

	res.TotalDuration = res.StatusDuration + res.RevListDuration + res.ForEachRefDuration
	return res, nil
}

func runGit(ctx context.Context, h host.Host, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	if err := host.Run(ctx, h, host.Command{Name: "git", Args: args, Env: gitEnv, Stdout: &stdout, Stderr: &stderr}); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// gitEnv makes reads non-interactive and lock-free.
var gitEnv = []string{"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"}
