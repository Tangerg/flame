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

// Use the same source columns with a background or a quotation rail.
const codeInset = 2

func (l Look) fence(ctx context.Context, info, source string) (grid.Drawable, error) {
	if !strings.EqualFold(info, "mermaid") {
		return l.source(info, source), nil
	}
	code := l.source("text", source)
	if !l.formulas.Plain && !stillOpen(ctx, source) {
		if drawn := l.diagram(source, code); drawn != nil {
			return drawn, nil
		}
	}
	return code, nil
}

func (l Look) source(info, source string) grid.Drawable {
	lines := l.Syntax.Lines(info, source)
	for _, line := range lines {
		for i := range line {
			line[i].Style = l.Code.Merge(line[i].Style)
		}
	}
	block := &rowBlock{lay: func(width int) []text.Row { return codeRows(lines, width) }}
	if l.Code.BG.Default() {
		return kit.Indent{Body: block, Left: codeInset, Rule: l.Theme.Glyphs.Vertical, RuleStyle: l.Theme.Divider}
	}
	frame := kit.Frame{Border: kit.NoBorder, Padding: layout.Inset{Left: codeInset}}
	return kit.Framed{Box: kit.Box{Theme: kit.Theme{Surface: l.Code}, Frame: frame}, Body: block}
}

// rowBlock keeps its rows for one width. A Markdown snapshot can be measured
// while another view draws it, so published rows stay immutable even when the
// two widths differ.
type rowBlock struct {
	lay   func(width int) []text.Row
	mu    sync.Mutex
	width int
	rows  []text.Row
}

func (b *rowBlock) layout(width int) []text.Row {
	if width <= 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.width != width {
		b.width, b.rows = width, b.lay(width)
	}
	return b.rows
}

func (b *rowBlock) HeightForWidth(width int) int { return len(b.layout(width)) }
func (b *rowBlock) Rows(width int) []text.Row    { return text.CloneRows(b.layout(width)) }

func (b *rowBlock) Draw(view grid.View) {
	width, _ := view.Size()
	DrawRows(view, b.layout(width))
}

func codeRows(lines []text.Line, width int) []text.Row {
	rows := make([]text.Row, 0, len(lines))
	for i, line := range lines {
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
	return rows
}
