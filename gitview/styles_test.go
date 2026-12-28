package gitview

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// checkTabs measures with the platform's text engine that a text shown as
// view is has tabs four columns wide.
func checkTabs(t *testing.T, view *nsgotest.View) {
	t.Helper()
	engine := nsgotest.PlatformTextEngine()
	if engine == nil {
		t.Log("no text engine to measure tabs with")
		return
	}
	base := core.Style{FontFamily: view.TextStyle.Font.Family, FontSize: view.TextStyle.Font.Size, AlignSelf: core.AlignStart}
	size := base.FontSize
	if len(view.Spans) > 0 {
		size = view.Spans[0].Style.Font.Size
	}
	text := func(id, content string) core.Node {
		return core.Text{TestID: id, Style: base, Spans: []core.Span{{Content: content, Style: core.Style{FontSize: size}}}}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{text("tabs", "\t\tX"), text("spaces", "        X")}}
	}, nsgotest.TextEngine(engine))
	tabs, spaces := app.Find("id:tabs").Frame.Size.Width, app.Find("id:spaces").Frame.Size.Width
	if math.Abs(float64(tabs-spaces)) > 1 {
		t.Errorf("two tabs before %q are %v wide, want the %v of eight spaces", view.Text, tabs, spaces)
	}
}

func TestSpaceTabs(t *testing.T) {
	for line, want := range map[string]string{"plain": "plain", "\t\tx": "        x", "ab\tx": "ab  x", "abcd\tx": "abcd    x", "é\tx\ty": "é   x   y"} {
		if got := spaceTabs(line); got != want {
			t.Errorf("spaceTabs(%q) = %q, want %q", line, got, want)
		}
	}
}
