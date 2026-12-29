package gitview

import (
	"path"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// fileKind is a file type's icon and color; a nil color uses the muted
// text color.
type fileKind struct {
	icon  func() *core.SVG
	color func() core.Color
}

// File type colors follow each ecosystem's own, darkened where needed to
// read on both light and dark backgrounds.
var (
	goColor     = fixedColor(core.RGB(0x00ADD8))
	reactColor  = fixedColor(core.RGB(0x149ECA))
	tsColor     = fixedColor(core.RGB(0x3178C6))
	jsColor     = fixedColor(core.RGB(0xD4A72C))
	gitColor    = fixedColor(core.RGB(0xF05032))
	mdColor     = fixedColor(core.RGB(0x519ABA))
	npmColor    = fixedColor(core.RGB(0xCB3837))
	imageColor  = fixedColor(core.RGB(0xA074C4))
	shellColor  = fixedColor(core.RGB(0x4EAA25))
	configColor = fixedColor(core.RGB(0x8D8D8D))
	styleColor  = fixedColor(core.RGB(0xC6538C))
)

// fileNames match whole names, case-insensitively, before extensions.
var fileNames = map[string]fileKind{
	".gitignore":        {lucide.GitBranch, gitColor},
	".gitattributes":    {lucide.GitBranch, gitColor},
	".gitmodules":       {lucide.GitBranch, gitColor},
	".gitkeep":          {lucide.GitBranch, gitColor},
	"license":           {lucide.Scale, jsColor},
	"license.md":        {lucide.Scale, jsColor},
	"license.txt":       {lucide.Scale, jsColor},
	"licence":           {lucide.Scale, jsColor},
	"copying":           {lucide.Scale, jsColor},
	"readme.md":         {lucide.BookOpen, mdColor},
	"changelog.md":      {lucide.FileClock, mdColor},
	"go.mod":            {lucide.Package, goColor},
	"go.sum":            {lucide.Lock, goColor},
	"go.work":           {lucide.Package, goColor},
	"go.work.sum":       {lucide.Lock, goColor},
	"package.json":      {lucide.Package, npmColor},
	"package-lock.json": {lucide.Lock, npmColor},
	"pnpm-lock.yaml":    {lucide.Lock, configColor},
	"yarn.lock":         {lucide.Lock, configColor},
	"bun.lock":          {lucide.Lock, configColor},
	"tsconfig.json":     {lucide.FileCog, tsColor},
	"dockerfile":        {lucide.Container, tsColor},
	"makefile":          {lucide.FileTerminal, configColor},
	".env":              {lucide.FileKey, configColor},
	".editorconfig":     {lucide.FileCog, configColor},
}

var fileExtensions = map[string]fileKind{
	".go":       {lucide.FileCode, goColor},
	".jsx":      {lucide.Atom, reactColor},
	".tsx":      {lucide.Atom, reactColor},
	".ts":       {lucide.FileCode, tsColor},
	".mts":      {lucide.FileCode, tsColor},
	".cts":      {lucide.FileCode, tsColor},
	".js":       {lucide.FileCode, jsColor},
	".mjs":      {lucide.FileCode, jsColor},
	".cjs":      {lucide.FileCode, jsColor},
	".md":       {lucide.FileText, mdColor},
	".mdx":      {lucide.FileText, mdColor},
	".markdown": {lucide.FileText, mdColor},
	".txt":      {lucide.FileText, nil},
	".json":     {lucide.FileBraces, jsColor},
	".yaml":     {lucide.FileCog, configColor},
	".yml":      {lucide.FileCog, configColor},
	".toml":     {lucide.FileCog, configColor},
	".css":      {lucide.FileCode, styleColor},
	".scss":     {lucide.FileCode, styleColor},
	".html":     {lucide.FileCode, gitColor},
	".sh":       {lucide.FileTerminal, shellColor},
	".zsh":      {lucide.FileTerminal, shellColor},
	".bash":     {lucide.FileTerminal, shellColor},
	".ps1":      {lucide.FileTerminal, tsColor},
	".png":      {lucide.FileImage, imageColor},
	".jpg":      {lucide.FileImage, imageColor},
	".jpeg":     {lucide.FileImage, imageColor},
	".gif":      {lucide.FileImage, imageColor},
	".webp":     {lucide.FileImage, imageColor},
	".bmp":      {lucide.FileImage, imageColor},
	".ico":      {lucide.FileImage, imageColor},
	".icns":     {lucide.FileImage, imageColor},
	".svg":      {lucide.FileImage, imageColor},
	".lock":     {lucide.Lock, configColor},
	".zip":      {lucide.FileArchive, configColor},
	".gz":       {lucide.FileArchive, configColor},
}

// fileKindOf chooses a file's icon by its name, then its extension.
func fileKindOf(name string) fileKind {
	base := name
	if strings.IndexByte(base, '/') >= 0 {
		base = path.Base(base)
	}
	// Fast path: lowercase ASCII basenames into a stack buffer to avoid
	// allocating a heap string on mixed-case names like README.md or Handler.go.
	var lowerBuf [64]byte
	if len(base) <= len(lowerBuf) {
		ascii := true
		hasUpper := false
		for i := 0; i < len(base); i++ {
			c := base[i]
			if c >= 0x80 {
				ascii = false
				break
			}
			if c >= 'A' && c <= 'Z' {
				hasUpper = true
				c += 'a' - 'A'
			}
			lowerBuf[i] = c
		}
		if ascii {
			if !hasUpper {
				return fileKindFromLower(base)
			}
			lb := lowerBuf[:len(base)]
			if k, ok := fileNames[string(lb)]; ok {
				return k
			}
			switch {
			case len(lb) >= 5 && string(lb[:5]) == ".env.":
				return fileNames[".env"]
			case len(lb) >= 7 && (string(lb[:7]) == "license" || string(lb[:7]) == "licence"):
				return fileNames["license"]
			case len(lb) >= 7 && string(lb[:7]) == "readme.":
				return fileNames["readme.md"]
			case len(lb) >= 8 && string(lb[len(lb)-8:]) == "_test.go":
				return fileKind{lucide.FileCheck, goColor}
			}
			for i := len(lb) - 1; i >= 0; i-- {
				if lb[i] == '.' {
					if k, ok := fileExtensions[string(lb[i:])]; ok {
						return k
					}
					break
				}
			}
			return fileKind{lucide.File, nil}
		}
	}
	return fileKindFromLower(strings.ToLower(base))
}

func fileKindFromLower(lower string) fileKind {
	if k, ok := fileNames[lower]; ok {
		return k
	}
	switch {
	case strings.HasPrefix(lower, ".env."):
		return fileNames[".env"]
	case strings.HasPrefix(lower, "license") || strings.HasPrefix(lower, "licence"):
		return fileNames["license"]
	case strings.HasPrefix(lower, "readme."):
		return fileNames["readme.md"]
	case strings.HasSuffix(lower, "_test.go"):
		return fileKind{lucide.FileCheck, goColor}
	}
	for i := len(lower) - 1; i >= 0; i-- {
		if lower[i] == '.' {
			if k, ok := fileExtensions[lower[i:]]; ok {
				return k
			}
			break
		}
	}
	return fileKind{lucide.File, nil}
}

// fileIcon is a file's type icon, as code editors' file trees show.
func fileIcon(cx *core.Scope, name string, size core.Points) core.Node {
	k := fileKindOf(name)
	color := k.color
	if color == nil {
		color = ui.ColorsOf(cx).Muted
	}
	return core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{tintedIcon(k.icon, size, color)}}
}

// changeTreeRow is the content of a changes tree row: a folder icon and a
// directory's name, or a file's type icon, its name and its added and
// deleted line counts. A file without counted lines, such as a binary file
// or a plain rename, shows Git's status letter, colored by kind.
func changeTreeRow(cx *core.Scope, name string, status byte, added, deleted int, dir bool) core.Node {
	colors := ui.ColorsOf(cx)
	name1 := line(name, 13, ui.Regular, colors.Text)
	name1.Style.FlexGrow = 1
	if status == 'D' && !dir {
		name1.Style.TextDecoration = core.TextDecorationLineThrough
	}
	var children []core.Node
	if dir {
		children = []core.Node{tintedIcon(lucide.Folder, 14, colors.Muted), name1}
	} else {
		children = []core.Node{fileIcon(cx, name, 14), name1}
		if added > 0 {
			children = append(children, line("+"+strconv.Itoa(added), 12, ui.Regular, colors.Up))
		}
		if deleted > 0 {
			children = append(children, line("−"+strconv.Itoa(deleted), 12, ui.Regular, colors.Danger))
		}
		if added == 0 && deleted == 0 {
			color := colors.Warn
			switch status {
			case 'A':
				color = colors.Up
			case 'D':
				color = colors.Danger
			case 'R':
				color = colors.Accent
			}
			children = append(children, line(string(status), 12, ui.Bold, color))
		}
	}
	r := row(6, children...)
	r.Style.FlexGrow, r.Style.FlexShrink, r.Style.MinWidth = 1, core.Shrink(1), core.Pt(0)
	return r
}
