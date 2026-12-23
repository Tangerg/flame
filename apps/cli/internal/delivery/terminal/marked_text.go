package terminal

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// markedText hangs a paragraph beside the mark that gives its state. Copied text
// keeps the mark because nothing else may name that state.
type markedText struct {
	*kit.Paragraph
	mark text.Line
}

func newMarkedText(mark text.Line, body string, style grid.Style) markedText {
	paragraph := kit.NewParagraph(body, style)
	paragraph.Indent = mark.Width()
	return markedText{Paragraph: paragraph, mark: mark}
}

func (m markedText) Draw(view grid.View) {
	m.mark.Draw(view, 0, 0)
	m.Paragraph.Draw(view)
}

func (m markedText) Rows(width int) []text.Row {
	rows := m.Paragraph.Rows(width)
	if len(rows) > 0 {
		rows[0].Content, rows[0].Offset = append(m.mark.Clone(), rows[0].Content...), 0
	}
	return rows
}
