package gitview

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"
)

func TestJapaneseHasEveryString(t *testing.T) {
	placeholder := regexp.MustCompile(`\{\w+\}`)
	placeholders := func(s string) []string {
		found := placeholder.FindAllString(s, -1)
		slices.Sort(found)
		return found
	}
	for key, en := range english {
		ja := japanese[key]
		if ja == "" {
			t.Errorf("%s has no Japanese string", key)
		} else if got, want := placeholders(ja), placeholders(en); !slices.Equal(got, want) {
			t.Errorf("%s has the placeholders %v in Japanese, want %v", key, got, want)
		}
	}
	for key := range japanese {
		if _, ok := english[key]; !ok {
			t.Errorf("%s exists only in Japanese", key)
		}
	}
}

func TestLanguageTagsPickTheirStrings(t *testing.T) {
	for tag, want := range map[string]string{
		"": "Cancel", "en-US": "Cancel", "fr-FR": "Cancel", "j": "Cancel",
		"zh-Hans": "取消", "zh_CN": "取消",
		"ja": "キャンセル", "ja-JP": "キャンセル", "ja_JP": "キャンセル", "JA": "キャンセル",
	} {
		v := New(Options{Language: tag, Dispatch: func(fn func()) { fn() }})
		if got := v.text("cancel"); got != want {
			t.Errorf("%q shows %q, want %q", tag, got, want)
		}
	}
}

func TestViewShowsJapanese(t *testing.T) {
	repo := testRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	v, app, wait := startView(t, Options{Language: "ja"})
	v.SetPath(repo)
	wait(func() bool { return v.repo.loaded && !v.repo.loading && v.current.loaded && !v.current.loading })
	app.Press("id:toolbar-" + opStash)
	app.WaitFor("text:未追跡のファイルも含める", time.Second)
	v.SetLanguage("en")
	app.WaitFor("text:Include untracked files", time.Second)
}
