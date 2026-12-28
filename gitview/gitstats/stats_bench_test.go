package gitstats

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func makeBenchStatsLog(n int) []byte {
	var b bytes.Buffer
	b.Grow(n * 64)
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.FixedZone("", 8*3600))
	authors := []struct{ name, email string }{
		{"Alice Dev", "alice@example.com"},
		{"Bob Builder", "bob@example.com"},
		{"Carol Engineer", "carol@example.com"},
		{"David Maintainer", "david@example.com"},
		{"Eve Reviewer", "eve@example.com"},
	}
	for i := 0; i < n; i++ {
		a := authors[i%len(authors)]
		ts := base.Add(-time.Duration(i) * 43 * time.Minute).Format(time.RFC3339)
		fmt.Fprintf(&b, "%s\x1f%s\x1f%s\x1e\n", a.name, a.email, ts)
	}
	return b.Bytes()
}

func BenchmarkParseLog_5000(b *testing.B) {
	data := makeBenchStatsLog(5000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stats, err := ParseLog(data)
		if err != nil || stats.TotalCommits != 5000 {
			b.Fatalf("stats=%d err=%v", stats.TotalCommits, err)
		}
	}
}

func BenchmarkParseLogReader_5000(b *testing.B) {
	data := makeBenchStatsLog(5000)
	var r bytes.Reader
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Reset(data)
		stats, err := ParseLogReader(&r)
		if err != nil || stats.TotalCommits != 5000 {
			b.Fatalf("stats=%d err=%v", stats.TotalCommits, err)
		}
	}
}

func TestParseLogFastPathParity(t *testing.T) {
	raw := []byte(
		"Alice\x1falice@example.com\x1f2024-02-29T23:30:00+09:00\x1e\n" +
			"Alice\x1falice@example.com\x1f2024-02-29T00:15:00-05:30\x1e\n" +
			"Bob\x1fbob@example.com\x1f2020-01-01T00:00:00.500Z\x1e\n" +
			"Bob\x1fbob@example.com\x1f2020-01-01T00:00:00.100Z\x1e\n" +
			"Carol\x1fcarol@example.com\x1f1999-12-31T18:45:00Z\x1e\n",
	)
	s1, err := ParseLog(raw)
	if err != nil {
		t.Fatalf("ParseLog: %v", err)
	}
	s2, err := ParseLogReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseLogReader: %v", err)
	}
	if s1.TotalCommits != 5 || s2.TotalCommits != 5 || s1.TotalAuthors != 3 {
		t.Fatalf("counts: %+v vs %+v", s1, s2)
	}
	wantFirst, _ := time.Parse(time.RFC3339, "1999-12-31T18:45:00Z")
	wantLast, _ := time.Parse(time.RFC3339, "2024-02-29T23:30:00+09:00")
	if !s1.FirstCommit.Equal(wantFirst) || !s1.LastCommit.Equal(wantLast) {
		t.Fatalf("bounds: first=%v last=%v", s1.FirstCommit, s1.LastCommit)
	}
	if !s2.FirstCommit.Equal(wantFirst) || !s2.LastCommit.Equal(wantLast) {
		t.Fatalf("reader bounds: first=%v last=%v", s2.FirstCommit, s2.LastCommit)
	}
	if s1.ByWeekday != s2.ByWeekday || s1.ByHour != s2.ByHour || len(s1.ByMonth) != 3 {
		t.Fatalf("buckets mismatch: %+v vs %+v", s1, s2)
	}
	// 1999-12-31=Fri(5), 2020-01-01=Wed(3) x2, 2024-02-29=Thu(4) x2.
	wantWD := [7]int{0, 0, 0, 2, 2, 1, 0}
	if s1.ByWeekday != wantWD {
		t.Fatalf("ByWeekday = %v, want %v", s1.ByWeekday, wantWD)
	}
}
