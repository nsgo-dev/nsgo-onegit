package main

import (
	"fmt"
	"strings"
	"testing"
)

func makeBenchPorcelainV2Output(dirtyFiles int) string {
	var b strings.Builder
	b.Grow(256 + dirtyFiles*90)
	b.WriteString("# branch.oid 0123456789abcdef0123456789abcdef01234567\x00")
	b.WriteString("# branch.head feature/perf-pass2\x00")
	b.WriteString("# branch.upstream origin/feature/perf-pass2\x00")
	b.WriteString("# branch.ab +3 -1\x00")
	for i := 0; i < dirtyFiles; i++ {
		fmt.Fprintf(&b, "1 .M N... 100644 100644 100644 %040x %040x pkg/mod%02d/file_%04d.go\x00", i+1, i+2, i%20, i)
	}
	return b.String()
}

func BenchmarkParseStatusBranch_500Files(b *testing.B) {
	raw := makeBenchPorcelainV2Output(500)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tr, detached, unborn, hasUp, hasAB := parseStatusBranch(raw)
		up := parseStatusUpstream(raw)
		if detached || unborn || !hasUp || !hasAB || tr.Ahead != 3 || tr.Behind != 1 || up != "origin/feature/perf-pass2" {
			b.Fatalf("unexpected: %+v up=%q", tr, up)
		}
	}
}

func BenchmarkParseRemoteURLConfig(b *testing.B) {
	raw := "remote.origin.url https://github.com/nsgo-dev/nsgo-onegit.git\n" +
		"remote.upstream.url git@github.com:nsgo-dev/nsgo-onegit.git\n" +
		"remote.gitlab.url ssh://git@gitlab.com/org/sub/nsgo-onegit.git\n"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		remotes := parseRemoteURLConfig(raw)
		prov, u := pickHostingRemote(remotes, "origin/main")
		if prov != "GitHub" || u == "" {
			b.Fatalf("prov=%q u=%q", prov, u)
		}
	}
}

func TestParseStatusBranchAndUpstreamEdgeCases(t *testing.T) {
	raw := makeBenchPorcelainV2Output(10)
	tr, detached, unborn, hasUp, hasAB := parseStatusBranch(raw)
	up := parseStatusUpstream(raw)
	if detached || unborn || !hasUp || !hasAB || tr.Ahead != 3 || tr.Behind != 1 || up != "origin/feature/perf-pass2" {
		t.Fatalf("unexpected: %+v detached=%v unborn=%v hasUp=%v hasAB=%v up=%q", tr, detached, unborn, hasUp, hasAB, up)
	}
	tr2, det2, unb2, hasUp2, hasAB2 := parseStatusBranch("# branch.oid (initial)\x00# branch.head main\x00")
	if det2 || !unb2 || hasUp2 || hasAB2 || tr2.Ahead != 0 || tr2.Behind != 0 {
		t.Fatalf("unborn: %+v det=%v unb=%v", tr2, det2, unb2)
	}
	_, det3, unb3, _, _ := parseStatusBranch("# branch.oid abc\x00# branch.head (detached)\x00")
	if !det3 || unb3 {
		t.Fatalf("detached: det=%v unb=%v", det3, unb3)
	}
}
