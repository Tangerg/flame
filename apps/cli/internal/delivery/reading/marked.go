package reading

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// Marked hangs a paragraph beside the mark that gives its state. Copied text
// keeps the mark because nothing else may name that state.
type Marked struct {
	*kit.Paragraph
	mark text.Line
}

func NewMarked(mark text.Line, body string, style grid.Style) Marked {
	paragraph := kit.NewParagraph(body, style)
	paragraph.Indent = mark.Width()
	return Marked{Paragraph: paragraph, mark: mark}
}

func (m Marked) Draw(view grid.View) {
	m.mark.Draw(view, 0, 0)
	m.Paragraph.Draw(view)
}

func (m Marked) Rows(width int) []text.Row {
	rows := m.Paragraph.Rows(width)
	if len(rows) > 0 {
		rows[0].Content, rows[0].Offset = append(m.mark.Clone(), rows[0].Content...), 0
	}
	return rows
}
