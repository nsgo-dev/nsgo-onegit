package gitlfs

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"testing"

	"github.com/nsgo-dev/nsgo-onegit/gitview/host"
)

func makeBenchLSFilesOutput(n int) []byte {
	var b bytes.Buffer
	b.Grow(n * 130)
	units := []string{"B", "KB", "KiB", "MB", "MiB", "GB"}
	for i := 0; i < n; i++ {
		marker := '*'
		if i%3 == 0 {
			marker = '-'
		}
		fmt.Fprintf(&b, "%064x %c assets/textures/level%02d/sprite_%04d.png (%d.%d %s)\n",
			i+1, marker, i%20, i, 1+i%500, i%10, units[i%len(units)])
	}
	return b.Bytes()
}

func makeBenchTrackedPatternsOutput(n int) []byte {
	var b bytes.Buffer
	b.WriteString("Listing tracked patterns\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "    assets/pkg%02d/**/*.bin%d (.gitattributes)\n", i%20, i)
	}
	b.WriteString("Listing excluded patterns\n")
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&b, "    vendor/skip%d/** (.gitattributes)\n", i)
	}
	return b.Bytes()
}

type benchLFSHost struct {
	data []byte
}

func (h benchLFSHost) OS() string { return "darwin" }
func (h benchLFSHost) Run(context.Context, host.Command) (int, error) {
	return 1, nil
}
func (h benchLFSHost) LookPath(context.Context, string) (string, error) { return "", fs.ErrNotExist }
func (h benchLFSHost) ReadFile(_ context.Context, _ string) ([]byte, error) {
	return h.data, nil
}
func (h benchLFSHost) WriteFile(context.Context, string, []byte, fs.FileMode) error { return nil }
func (h benchLFSHost) Stat(context.Context, string) (host.FileInfo, error) {
	return host.FileInfo{}, fs.ErrNotExist
}
func (h benchLFSHost) Lstat(context.Context, string) (host.FileInfo, error) {
	return host.FileInfo{}, fs.ErrNotExist
}
func (h benchLFSHost) Readlink(context.Context, string) (string, error)    { return "", fs.ErrNotExist }
func (h benchLFSHost) MkdirAll(context.Context, string, fs.FileMode) error { return nil }
func (h benchLFSHost) MkdirTemp(context.Context, string) (string, error)   { return "", fs.ErrNotExist }
func (h benchLFSHost) RemoveAll(context.Context, string) error             { return nil }

func BenchmarkParseLSFiles_1000(b *testing.B) {
	data := makeBenchLSFilesOutput(1000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		files := ParseLSFiles(data)
		if len(files) != 1000 {
			b.Fatalf("len=%d", len(files))
		}
	}
}

func BenchmarkParseTrackedPatterns_200(b *testing.B) {
	data := makeBenchTrackedPatternsOutput(200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pats := ParseTrackedPatterns(data)
		if len(pats) != 200 {
			b.Fatalf("len=%d", len(pats))
		}
	}
}

func BenchmarkHasLFSFilter_NoLFS(b *testing.B) {
	var buf bytes.Buffer
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&buf, "pkg/module%02d/*.go text eol=lf diff=golang\n", i%30)
	}
	f := files{ctx: context.Background(), h: benchLFSHost{data: buf.Bytes()}, os: "darwin"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if f.hasLFSFilter("/repo/.gitattributes") {
			b.Fatal("unexpected lfs")
		}
	}
}

func TestParseHumanSizeAndHasLFSFilterEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"42 B", 42, true},
		{"1.5 kb", 1500, true},
		{"2 KiB", 2048, true},
		{"1.5 MB", 1500000, true},
		{"1 MiB", 1048576, true},
		{"2 GB", 2000000000, true},
		{"1 GiB", 1073741824, true},
		{"1 TB", 1000000000000, true},
		{"1 TiB", 1099511627776, true},
		{"10   MiB", 10485760, true},
		{"10 MB extra", 0, false},
		{"bad", 0, false},
		{"-1 B", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseHumanSize(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseHumanSize(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	// Commented or pattern-only filter=lfs must not trigger.
	fFalse := files{ctx: context.Background(), h: benchLFSHost{data: []byte("# *.bin filter=lfs\nfilter=lfs text\n")}, os: "darwin"}
	if fFalse.hasLFSFilter("/repo/.gitattributes") {
		t.Fatal("expected false for comment/pattern-only filter=lfs")
	}
	fTrue := files{ctx: context.Background(), h: benchLFSHost{data: []byte("*.bin diff=lfs filter=lfs merge=lfs -text\n")}, os: "darwin"}
	if !fTrue.hasLFSFilter("/repo/.gitattributes") {
		t.Fatal("expected true for attribute filter=lfs")
	}
}

func BenchmarkParseStatusJSON_200(b *testing.B) {
	var buf bytes.Buffer
	buf.WriteString(`{"files":{`)
	for i := 0; i < 200; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		fmt.Fprintf(&buf, `"assets/pkg%02d/blob_%04d.bin":{"status":"modified"}`, i%10, i)
	}
	buf.WriteString(`}}`)
	data := buf.Bytes()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st, err := ParseStatusJSON(data)
		if err != nil || len(st) != 200 {
			b.Fatalf("st=%d err=%v", len(st), err)
		}
	}
}

func BenchmarkParseLocksJSON_100(b *testing.B) {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i := 0; i < 100; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		fmt.Fprintf(&buf, `{"id":"%d","path":"assets/level%02d/map_%03d.pak","owner":{"name":"dev%d"},"locked_at":"2026-06-01T12:00:00Z"}`,
			i+1, i%10, i, i%7)
	}
	buf.WriteByte(']')
	data := buf.Bytes()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		locks, err := ParseLocksJSON(data)
		if err != nil || len(locks) != 100 {
			b.Fatalf("locks=%d err=%v", len(locks), err)
		}
	}
}
