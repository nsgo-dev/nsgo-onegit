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
