package gitview

import (
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// tintedIcon draws a Lucide glyph size points square in the tint, which it follows.
func tintedIcon(svg func() *core.SVG, size core.Points, tint func() core.Color) core.Node {
	i := core.Icon{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size)}, StyleFunc: textStyle(tint)}
	if svg != nil {
		i.SVG = svg()
	}
	return i
}

// styledText is a text in the color c, which it follows.
func styledText(content string, size core.Points, weight core.FontWeight, c func() core.Color) core.Text {
	return core.Text{Content: content, Style: core.Style{FontSize: size, FontWeight: weight}, StyleFunc: textStyle(c)}
}

// textStyle is a style of only the text color c.
func textStyle(c func() core.Color) func() core.Style {
	return func() core.Style { return core.Style{Color: c()} }
}

// fillStyle is a style of only the background c.
func fillStyle(c func() core.Color) func() core.Style {
	return func() core.Style { return core.Style{Background: c()} }
}

// inheritedColor leaves an icon the text color around it.
func inheritedColor() core.Color { return 0 }

// fixedColor is c in every theme.
func fixedColor(c core.Color) func() core.Color { return func() core.Color { return c } }

// codeSize is the size of source and command output outside diffs.
const codeSize core.Points = 11.5

// codeText is source or command output whose tabs are four columns wide, as
// a diff's, and stay tabs when copied. NSGo puts tab stops every eight spaces
// of the text's own font, whatever its spans', so the text is half the size
// of the span it shows.
func codeText(content string, c func() core.Color) core.Text {
	return core.Text{Style: core.Style{FontFamily: ui.Mono, FontSize: codeSize / 2}, StyleFunc: textStyle(c),
		Spans: []core.Span{{Content: content, Style: core.Style{FontSize: codeSize}}}}
}

// spaceTabs replaces the tabs of a line with spaces up to the next of its
// stops, four columns apart. It suits a line that is cut with an ellipsis,
// which Windows would draw at codeText's half size, and never copied.
func spaceTabs(line string) string {
	firstTab := strings.IndexByte(line, '\t')
	if firstTab < 0 {
		return line
	}
	tabCount := strings.Count(line[firstTab:], "\t")
	var b strings.Builder
	b.Grow(len(line) + tabCount*3)
	column := 0
	runStart := 0
	for i := 0; i < len(line); {
		c := line[i]
		if c == '\t' {
			if i > runStart {
				b.WriteString(line[runStart:i])
			}
			n := 4 - column%4
			b.WriteString("    "[:n])
			column += n
			i++
			runStart = i
			continue
		}
		if c < utf8.RuneSelf {
			column++
			i++
			continue
		}
		_, sz := utf8.DecodeRuneInString(line[i:])
		column++
		i += sz
	}
	if runStart < len(line) {
		b.WriteString(line[runStart:])
	}
	return b.String()
}
