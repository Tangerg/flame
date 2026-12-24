package terminal

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	factTimeLayout     = "2006-01-02 15:04"
	factColumnGap      = 3
	minWrappedFactCell = 24
)

type fact struct{ label, value string }

type factColumn struct {
	title  string
	number bool
}

// factTable names each row in its first column.
type factTable struct {
	columns []factColumn
	rows    [][]string
}

func (t factTable) section(title string) toolSection {
	return toolSection{Title: title, Style: toolSectionTable, Table: t.withoutEmptyColumns()}
}

func (t factTable) withoutEmptyColumns() factTable {
	kept := factTable{rows: make([][]string, len(t.rows))}
	for i, column := range t.columns {
		if i > 0 && !slices.ContainsFunc(t.rows, func(row []string) bool {
			return row[i] != "" && (!column.number || row[i] != "0")
		}) {
			continue
		}
		kept.columns = append(kept.columns, column)
		for j, row := range t.rows {
			kept.rows[j] = append(kept.rows[j], strings.Join(strings.Fields(row[i]), " "))
		}
	}
	return kept
}

// lines wraps only the longest column. When even that leaves it too narrow to
// read, each row becomes a record of its own.
func (t factTable) lines(theme kit.Theme, room int) []text.Line {
	widths := make([]int, len(t.columns))
	used := factColumnGap * (len(t.columns) - 1)
	for i, column := range t.columns {
		widths[i] = text.Width(column.title)
		for _, row := range t.rows {
			widths[i] = max(widths[i], text.Width(row[i]))
		}
		used += widths[i]
	}
	if used > room {
		longest := slices.Index(widths, slices.Max(widths))
		left := room - (used - widths[longest])
		if left < minWrappedFactCell {
			return t.records(theme, room)
		}
		widths[longest] = left
	}
	header := make([]string, len(t.columns))
	for i, column := range t.columns {
		header[i] = column.title
	}
	var lines []text.Line
	if strings.Join(header, "") != "" {
		lines = t.appendRow(lines, header, widths, theme.Muted)
	}
	for _, row := range t.rows {
		lines = t.appendRow(lines, row, widths, theme.Text)
	}
	return lines
}

func (t factTable) appendRow(lines []text.Line, cells []string, widths []int, style grid.Style) []text.Line {
	wrapped, height := make([][]text.Wrapped, len(cells)), 1
	for i, cell := range cells {
		wrapped[i] = text.Of(cell, style).Wrap(widths[i])
		height = max(height, len(wrapped[i]))
	}
	for physical := range height {
		var line text.Line
		for i, width := range widths {
			if i > 0 {
				line = append(line, text.Span{Text: strings.Repeat(" ", factColumnGap)})
			}
			var cell text.Line
			if physical < len(wrapped[i]) {
				cell = wrapped[i][physical].Line
			}
			align := layout.Start
			if t.columns[i].number {
				align = layout.End
			}
			if i == len(widths)-1 && align == layout.Start {
				width = 0
			}
			line = append(line, cell.Pad(width, align)...)
		}
		lines = append(lines, line)
	}
	return lines
}

func (t factTable) records(theme kit.Theme, room int) []text.Line {
	var lines []text.Line
	for i, row := range t.rows {
		if i > 0 {
			lines = append(lines, nil)
		}
		facts := make([]fact, 0, len(row))
		for j, value := range row[1:] {
			facts = append(facts, fact{t.columns[j+1].title, value})
		}
		for _, wrapped := range text.Of(row[0], theme.Strong).Wrap(room) {
			lines = append(lines, wrapped.Line)
		}
		lines = append(lines, factLines(theme, facts, room)...)
	}
	return lines
}

func factLines(theme kit.Theme, facts []fact, room int) []text.Line {
	const gap = 2
	facts = slices.DeleteFunc(slices.Clone(facts), func(fact fact) bool { return fact.value == "" })
	labels := 0
	for _, fact := range facts {
		labels = max(labels, text.Width(fact.label))
	}
	if labels > 0 {
		labels += gap
	}
	var lines []text.Line
	for _, fact := range facts {
		for i, wrapped := range text.Of(fact.value, theme.Text).Wrap(max(room-labels, 1)) {
			label := ""
			if i == 0 {
				label = fact.label
			}
			lines = append(lines, append(text.Of(label, theme.Muted).Pad(labels, layout.Start), wrapped.Line...))
		}
	}
	return lines
}

// fittedLines lays its text out again when the reader changes width.
type fittedLines struct {
	lay   func(room int) []text.Line
	width int
	body  *kit.Code
}

var _ text.Projector = (*fittedLines)(nil)

func (f *fittedLines) at(width int) *kit.Code {
	width = max(width, 1)
	if f.body == nil || f.width != width {
		f.width, f.body = width, kit.NewCode(f.lay(width))
	}
	return f.body
}

func (f *fittedLines) HeightForWidth(width int) int { return f.at(width).HeightForWidth(width) }

func (f *fittedLines) Rows(width int) []text.Row { return f.at(width).Rows(width) }

func (f *fittedLines) Draw(view grid.View) {
	width, _ := view.Size()
	f.at(width).Draw(view)
}
