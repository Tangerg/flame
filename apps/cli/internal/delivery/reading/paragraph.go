package reading

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// Paragraph is plain text as a person typed it. Chinese, Japanese and Korean
// break by their own rules, which Oolong leaves to its caller.
type Paragraph struct {
	*kit.Paragraph
	reflow bool
	width  int
	rows   []text.Row
}

func NewParagraph(source string, style grid.Style) *Paragraph {
	return &Paragraph{Paragraph: kit.NewParagraph(source, style), reflow: containsCJK(source)}
}

func (p *Paragraph) display(width int) []text.Row {
	if !p.reflow {
		return nil
	}
	if width != p.width {
		p.width = width
		lines := p.Paragraph.Rows(width)
		p.rows = make([]text.Row, 0, len(lines))
		for start := 0; start < len(lines); {
			end := paragraphEnd(lines, start)
			// A submitted line that fits can keep the layout the author typed.
			p.rows, _ = appendParagraph(p.rows, lines[start:end], width, width)
			start = end
		}
	}
	return p.rows
}

func (p *Paragraph) HeightForWidth(width int) int {
	if rows := p.display(width); rows != nil {
		return len(rows)
	}
	return p.Paragraph.HeightForWidth(width)
}

func (p *Paragraph) Rows(width int) []text.Row {
	if rows := p.display(width); rows != nil {
		return text.CloneRows(rows)
	}
	return p.Paragraph.Rows(width)
}

func (p *Paragraph) Draw(view grid.View) {
	width, _ := view.Size()
	if rows := p.display(width); rows != nil {
		DrawRows(view, rows)
		return
	}
	p.Paragraph.Draw(view)
}

// DrawRows paints rows that were already laid out for this width.
func DrawRows(view grid.View, rows []text.Row) {
	visible := view.Visible()
	for y := visible.Min.Y; y < min(visible.Max.Y, len(rows)); y++ {
		rows[y].Content.Draw(view, rows[y].Offset, y)
	}
}

// OneLine is text for a row that has no room for a second one.
func OneLine(value string) string {
	return text.Printable(strings.Join(strings.Fields(value), " "))
}
