package reading

import (
	"context"
	"strings"
	"sync"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// diagram stands for a picture until one is drawn.
type diagram struct {
	*text.Block
	source string
}

// Use the same source columns with a background or a quotation rail.
const codeInset = 2

func (l Look) fence(_ context.Context, info, source string) (grid.Drawable, error) {
	lines := l.Syntax.Lines(info, source)
	if info == "mermaid" {
		return &diagram{Block: text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true}), source: source}, nil
	}
	for _, line := range lines {
		for i := range line {
			line[i].Style = l.Code.Merge(line[i].Style)
		}
	}
	block := &fencedCode{lines: lines}
	if l.Code.BG.Default() {
		return kit.Indent{Body: block, Left: codeInset, Rule: l.Theme.Glyphs.Vertical, RuleStyle: l.Theme.Divider}, nil
	}
	frame := kit.Frame{Border: kit.NoBorder, Padding: layout.Inset{Left: codeInset}}
	return kit.Framed{Box: kit.Box{Theme: kit.Theme{Surface: l.Code}, Frame: frame}, Body: block}, nil
}

// A Markdown snapshot can be measured while another view draws it.
// Published rows stay immutable, even when the two widths differ.
type fencedCode struct {
	lines []text.Line
	mu    sync.Mutex
	width int
	rows  []text.Row
}

func (c *fencedCode) layout(width int) []text.Row {
	if width <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.width == width {
		return c.rows
	}
	rows := make([]text.Row, 0, len(c.lines))
	for i, line := range c.lines {
		wrapped := line.Wrap(width)
		// Word wrapping can leave the indentation on a row of its own.
		// A quote starting at the first visible token would then lose it.
		if len(wrapped) > 1 && strings.TrimSpace(wrapped[0].Line.String()) == "" {
			block := text.NewLayout(text.LayoutConfig{
				Lines: []text.Line{line.ExpandTabs()}, Width: width, Wrap: text.WrapGraphemes,
			})
			for _, part := range block.Rows() {
				rows = append(rows, text.Row{SourceLine: i + 1, Content: part.Content, Joined: part.Joined})
			}
			continue
		}
		for _, part := range wrapped {
			rows = append(rows, text.Row{SourceLine: i + 1, Content: part.Line, Joined: part.Joined, Gap: part.Gap})
		}
	}
	c.width, c.rows = width, rows
	return rows
}

func (c *fencedCode) HeightForWidth(width int) int { return len(c.layout(width)) }
func (c *fencedCode) Rows(width int) []text.Row    { return text.CloneRows(c.layout(width)) }

func (c *fencedCode) Draw(view grid.View) {
	width, _ := view.Size()
	DrawRows(view, c.layout(width))
}
