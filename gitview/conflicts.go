package gitview

import (
	"io/fs"
	"strings"
)

// ConflictChoice selects which side(s) of a conflict hunk to keep.
type ConflictChoice int

const (
	ChoiceNone ConflictChoice = iota
	ChoiceOurs
	ChoiceTheirs
	ChoiceBoth
)

// ConflictBlock is either an unchanged context section or a parsed Git
// conflict hunk with optional base, ours, and theirs text.
type ConflictBlock struct {
	IsConflict  bool
	Text        string
	OursLabel   string
	TheirsLabel string
	Base        string
	Ours        string
	Theirs      string
	Choice      ConflictChoice
}

func trimConflictLineEnd(line string) string {
	for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
		line = line[:len(line)-1]
	}
	return line
}

func nextConflictLine(text string, pos int) (line string, next int) {
	if idx := strings.IndexByte(text[pos:], '\n'); idx >= 0 {
		end := pos + idx + 1
		return text[pos:end], end
	}
	return text[pos:], len(text)
}

// ParseConflictBlocks splits conflicted file text into plain context blocks
// and Git conflict hunks (supporting both standard 2-way and diff3 markers).
func ParseConflictBlocks(text string) []ConflictBlock {
	if text == "" {
		return nil
	}
	var blocks []ConflictBlock
	plainStart := 0
	for pos := 0; pos < len(text); {
		idx := strings.Index(text[pos:], "<<<<<<<")
		if idx < 0 {
			break
		}
		markerPos := pos + idx
		if markerPos > 0 && text[markerPos-1] != '\n' {
			// Marker is mid-line; advance past this line.
			_, pos = nextConflictLine(text, markerPos)
			continue
		}
		line, next := nextConflictLine(text, markerPos)
		trimmed := trimConflictLineEnd(line)
		oursLabel := strings.TrimSpace(trimmed[7:])
		oursStart, oursEnd := next, next
		baseStart, baseEnd := next, next
		theirsStart, theirsEnd := next, next
		stage := 0 // 0=ours, 1=base, 2=theirs
		closed := false
		theirsLabel := ""
		j := next
		for j < len(text) {
			ln, jNext := nextConflictLine(text, j)
			switch {
			case stage == 0 && strings.HasPrefix(ln, "|||||||"):
				stage = 1
				baseStart, baseEnd = jNext, jNext
			case (stage == 0 || stage == 1) && strings.HasPrefix(ln, "======="):
				stage = 2
				theirsStart, theirsEnd = jNext, jNext
			case stage == 2 && strings.HasPrefix(ln, ">>>>>>>"):
				theirsLabel = strings.TrimSpace(trimConflictLineEnd(ln)[7:])
				closed = true
			default:
				switch stage {
				case 0:
					oursEnd = jNext
				case 1:
					baseEnd = jNext
				case 2:
					theirsEnd = jNext
				}
			}
			j = jNext
			if closed {
				break
			}
		}
		if !closed {
			// Unterminated marker: keep remaining lines verbatim as plain text.
			break
		}
		if blocks == nil {
			blocks = make([]ConflictBlock, 0, 8)
		}
		if markerPos > plainStart {
			blocks = append(blocks, ConflictBlock{Text: text[plainStart:markerPos]})
		}
		blocks = append(blocks, ConflictBlock{
			IsConflict:  true,
			OursLabel:   oursLabel,
			TheirsLabel: theirsLabel,
			Base:        text[baseStart:baseEnd],
			Ours:        text[oursStart:oursEnd],
			Theirs:      text[theirsStart:theirsEnd],
		})
		pos = j
		plainStart = j
	}
	if plainStart < len(text) {
		blocks = append(blocks, ConflictBlock{Text: text[plainStart:]})
	}
	return blocks
}

// ConflictHunkCount counts conflict hunks and how many still need a choice.
func ConflictHunkCount(blocks []ConflictBlock) (total, unresolved int) {
	for _, b := range blocks {
		if b.IsConflict {
			total++
			if b.Choice == ChoiceNone {
				unresolved++
			}
		}
	}
	return total, unresolved
}

// BuildResolvedText assembles the resolved file content from blocks.
func BuildResolvedText(blocks []ConflictBlock) string {
	total := 0
	for i := range blocks {
		b := &blocks[i]
		if !b.IsConflict {
			total += len(b.Text)
			continue
		}
		switch b.Choice {
		case ChoiceOurs:
			total += len(b.Ours)
		case ChoiceTheirs:
			total += len(b.Theirs)
		case ChoiceBoth:
			total += len(b.Ours) + len(b.Theirs)
		}
	}
	var out strings.Builder
	out.Grow(total)
	for i := range blocks {
		b := &blocks[i]
		if !b.IsConflict {
			out.WriteString(b.Text)
			continue
		}
		switch b.Choice {
		case ChoiceOurs:
			out.WriteString(b.Ours)
		case ChoiceTheirs:
			out.WriteString(b.Theirs)
		case ChoiceBoth:
			out.WriteString(b.Ours)
			out.WriteString(b.Theirs)
		}
	}
	return out.String()
}

// ConflictStages reads index stages :1: (base), :2: (ours), and :3: (theirs)
// for a conflicted file. Missing stages return nil bytes.
func (g Git) ConflictStages(top, relPath string) (base, ours, theirs []byte, err error) {
	readStage := func(stage string) []byte {
		data, e := g.output(readTimeout, top, "--no-optional-locks", "show", stage+":"+relPath)
		if e != nil {
			return nil
		}
		return data
	}
	base = readStage(":1")
	ours = readStage(":2")
	theirs = readStage(":3")
	return base, ours, theirs, nil
}

// WriteAndStageConflict writes resolved bytes to top/relPath and stages it.
func (g Git) WriteAndStageConflict(top, relPath string, data []byte) error {
	full := g.join(top, relPath)
	perm := fs.FileMode(0o644)
	if info, err := g.stat(full); err == nil {
		perm = info.Mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
	}
	if err := g.writeFile(full, data, perm); err != nil {
		return err
	}
	_, err := g.Run(top, "--literal-pathspecs", "add", "--", relPath)
	return err
}
