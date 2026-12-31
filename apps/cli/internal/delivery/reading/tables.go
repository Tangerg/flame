package reading

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
)

// columnGap sets apart values that stand on one row.
const columnGap = 3

// Oolong's grid pads each physical row to the column boundaries. A value
// split by that padding is no longer one searchable or copyable string.
// Ask the same Markdown block for its labeled records when the grid wraps.
func (s *section) tableRows(top int) []text.Row {
	p := s.page
	rows := p.doc.RowSequence(p.width)
	for y := top; y < s.end-2; y++ {
		row := rows.At(y)
		if row.Offset != 0 || row.Joined || row.SourceLine != 0 {
			return nil
		}
		if y == top || len(row.Content) == 0 {
			continue
		}
		columns := p.tableColumns(row.Content)
		if columns == 0 {
			continue
		}
		// Keep the headings once if repeating them in every record
		// would take more rows than the fields themselves.
		if y-top > columns || row.Content.Width() < p.width {
			return nil
		}
		if s.fields == nil {
			// At the width of just the separators, no populated grid fits.
			room := max(1, (columns-1)*text.Width(p.rail.Text))
			s.fields = p.tableFields(s.block.Rows(room))
		}
		// Oolong puts one empty line between records.
		count := (len(s.fields) + 1) / (columns + 1)
		if count == 0 || count*(columns+1) != len(s.fields)+1 || s.end-y-1 <= count {
			return nil
		}
		return compactTableRecords(s.fields, columns, p.width, top-s.start)
	}
	return nil
}

// Only the renderer's complete table rule identifies a grid. Literal
// separators in prose and code retain their original projection.
func (p *sections) tableColumns(line text.Line) int {
	columns := 1
	for _, span := range line {
		switch span {
		case p.rail:
			columns++
		case p.rule:
		default:
			return 0
		}
	}
	return columns
}

func (p *sections) tableFields(rows []text.Row) []text.Line {
	var fields []text.Line
	for _, row := range rows {
		if !row.Joined {
			fields = append(fields, row.Content)
			continue
		}
		i := len(fields) - 1
		if row.Gap != "" {
			fields[i] = append(fields[i], text.Span{Text: row.Gap})
		}
		fields[i] = append(fields[i], row.Content...)
	}
	// Recurring labels need less emphasis than a single heading. Leave
	// inline styles and links in the label alone.
	for _, field := range fields {
		colon := slices.IndexFunc(field, func(span text.Span) bool {
			return span.Style == p.rule.Style && strings.HasPrefix(span.Text, ":")
		})
		if colon < 0 {
			continue
		}
		field[colon].Style = p.label
		for i, span := range field[:colon] {
			if span.Style == p.heading && span.Link == "" {
				field[i].Style = p.label
			}
		}
	}
	return fields
}

func compactTableRecords(fields []text.Line, columns, width, gap int) []text.Row {
	rows := make([]text.Row, gap, len(fields)+gap)
	previous := 0
	for start := 0; start < len(fields); start += columns + 1 {
		var record []text.Row
		used := 0
		for _, field := range fields[start : start+columns] {
			size := field.Width()
			switch {
			case len(field) == 0:
				continue
			case size > width:
				record = appendTableField(record, field, width)
				used = width
			case len(record) == 0 || used+columnGap+size > width:
				record = append(record, text.Row{Content: slices.Clip(field)})
				used = size
			default:
				last := &record[len(record)-1]
				// Keep short fields on tab stops where space permits.
				space := text.TabStop - used%text.TabStop
				if space < columnGap {
					space += text.TabStop
				}
				if used+space+size > width {
					space = columnGap
				}
				last.Content = append(last.Content, text.Span{Text: strings.Repeat(" ", space)})
				last.Content = append(last.Content, field...)
				used += space + size
			}
		}
		if len(record) == 0 {
			record = []text.Row{{}}
		}
		if start > 0 && (previous > 1 || len(record) > 1) {
			rows = append(rows, text.Row{})
		}
		rows = append(rows, record...)
		previous = len(record)
	}
	return rows
}

func appendTableField(rows []text.Row, field text.Line, width int) []text.Row {
	first := len(rows)
	for _, wrap := range field.Wrap(width) {
		rows = append(rows, text.Row{Content: wrap.Line, Joined: wrap.Joined, Gap: wrap.Gap})
	}
	// Move a split path segment onto the next row when it fits there.
	// Start at the end so a whole filename gets the first claim on the space.
	for i := len(rows) - 1; i > first; i-- {
		before, after := &rows[i-1].Content, &rows[i]
		if after.Gap != "" {
			continue
		}
		value := before.String()
		at := strings.LastIndexAny(value, "/\\") + 1
		if at == 0 || at == len(value) || before.NormalizeOffset(at, text.Forward) != at {
			continue
		}
		tail := before.Slice(at, len(value))
		if tail.Width()+after.Content.Width() <= width {
			*before = before.Slice(0, at)
			after.Content = append(tail, after.Content...)
		}
	}
	return rows
}
