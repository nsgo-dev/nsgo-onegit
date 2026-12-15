package host

import (
	"path/filepath"
	"runtime"
	"testing"
)

// TestPathsMatchFilepath checks the portable path functions against
// path/filepath for the OS the test runs on, so running it on Windows and
// on macOS or Linux covers both syntaxes.
func TestPathsMatchFilepath(t *testing.T) {
	localOS = ""
	t.Cleanup(func() { localOS = runtime.GOOS })
	goos := runtime.GOOS
	paths := []string{"", ".", "..", "/", "a", "a/b", "/a/b/", "a//b/../c", "/a/./b/..",
		`C:`, `C:\`, `C:/`, `C:\a\b`, `C:/a/b/`, `c:a\b`, `C:\a\..\..\b`, `\a\b`, `\\host\share`,
		`\\host\share\`, `\\host\share\a\b`, `//host/share/a`, `a\b/c`, `C:\a\b.txt`}
	for _, p := range paths {
		if got, want := Clean(goos, p), filepath.Clean(p); got != want {
			t.Errorf("Clean(%q) = %q, want %q", p, got, want)
		}
		if got, want := Dir(goos, p), filepath.Dir(p); got != want {
			t.Errorf("Dir(%q) = %q, want %q", p, got, want)
		}
		if got, want := Base(goos, p), filepath.Base(p); got != want {
			t.Errorf("Base(%q) = %q, want %q", p, got, want)
		}
		if got, want := IsAbs(goos, p), filepath.IsAbs(p); got != want {
			t.Errorf("IsAbs(%q) = %v, want %v", p, got, want)
		}
		if got, want := FromSlash(goos, p), filepath.FromSlash(p); got != want {
			t.Errorf("FromSlash(%q) = %q, want %q", p, got, want)
		}
		if got, want := ToSlash(goos, p), filepath.ToSlash(p); got != want {
			t.Errorf("ToSlash(%q) = %q, want %q", p, got, want)
		}
		for _, q := range []string{"", "x", "x/y", `..\z`} {
			if got, want := Join(goos, p, q), filepath.Join(p, q); got != want {
				t.Errorf("Join(%q, %q) = %q, want %q", p, q, got, want)
			}
		}
	}
}
