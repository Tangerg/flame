package terminal

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// A table can change the projected text when its columns wrap. Give each
// Markdown block its own selection and search coordinates in the reader.
func (m *markdownBlock) readerBody() kit.Stack {
	if m.page != nil {
		return m.body()
	}
	blocks := m.doc.Blocks()
	if len(blocks) < 2 {
		return m.body()
	}
	return m.withDiagnostic(m.markdownPage(blocks).body)
}

func (m *markdownBlock) markdownPage(blocks []markdown.Block) *markdownPage {
	page := &markdownPage{
		doc:      m.doc,
		body:     make(kit.Stack, len(blocks)),
		sections: make([]markdownSection, len(blocks)),
		rule:     text.Span{Text: m.theme.Glyphs.Rule, Style: m.theme.Divider, BreakBefore: true},
		rail:     text.Span{Text: " " + m.theme.Glyphs.Vertical.String() + " ", Style: m.theme.Divider, BreakBefore: true},
		heading:  m.theme.Strong,
		label:    m.theme.Muted,
	}
	for i, block := range blocks {
		page.sections[i] = markdownSection{page: page, block: block}
		page.body[i] = &page.sections[i]
	}
	return page
}

type markdownPage struct {
	body           kit.Stack
	previous       *markdownPage
	doc            *markdown.Snapshot
	sections       []markdownSection
	width          int
	cjk            bool
	rule, rail     text.Span
	heading, label grid.Style
}

type markdownSection struct {
	page       *markdownPage
	block      markdown.Block
	start, end int
	fields     []text.Line
	rows       []text.Row
	margins    []proseMargin
}

// The last shared row may belong to a table or paragraph still growing.
// Only keep sections that end before it.
func (p *markdownPage) keepSections(width int) int {
	previous := p.previous
	p.previous = nil
	if previous == nil || previous.width != width {
		return 0
	}
	shared := text.SharedRows(previous.doc.RowSequence(width), p.doc.RowSequence(width))
	kept := 0
	for i := range min(len(previous.sections), len(p.sections)) {
		prior := &previous.sections[i]
		if prior.end >= shared {
			break
		}
		s := &p.sections[i]
		s.start, s.end = prior.start, prior.end
		s.fields, s.rows, s.margins = prior.fields, prior.rows, prior.margins
		kept++
	}
	return kept
}

// Include the gap with the block it introduces. Only the whole document
// knows which quotation rails continue through that gap.
func (p *markdownPage) layout(width int) {
	if width == p.width {
		return
	}
	p.width = width
	kept := p.keepSections(width)
	top := 0
	if kept > 0 {
		top = p.sections[kept-1].end
	}
	for i := kept; i < len(p.sections); i++ {
		s := &p.sections[i]
		s.start = top
		height := s.block.HeightForWidth(width)
		if height > 0 && top > 0 && s.block.BlankBefore() {
			top++
		}
		s.end = top + height
		s.rows, s.margins = nil, nil
		// A wrapped grid needs a header, a rule and at least two body rows.
		if height >= 4 {
			s.rows = s.tableRows(top)
		}
		if p.cjk && s.rows == nil && (height > 1 || width > proseColumns) {
			s.rows, s.margins = s.proseRows(top)
		}
		top = s.end
	}
}

func (s *markdownSection) HeightForWidth(width int) int {
	s.page.layout(width)
	if s.rows != nil {
		return len(s.rows)
	}
	return s.end - s.start
}

func (s *markdownSection) Draw(view grid.View) {
	width, _ := view.Size()
	s.page.layout(width)
	if s.rows == nil {
		s.page.doc.Draw(view.Sub(grid.Area(0, -s.start, width, s.end)))
		return
	}
	if s.margins == nil {
		drawRows(view, s.rows)
		return
	}
	visible := view.Visible()
	for y := visible.Min.Y; y < min(visible.Max.Y, len(s.rows)); y++ {
		margin := s.margins[y]
		if margin.columns > 0 {
			band := view.Sub(grid.Area(0, y, margin.columns, 1))
			s.page.doc.Draw(band.Sub(grid.Area(0, -s.start-margin.source, width, s.end)))
			// A paragraph that fit on one source row has no continuation
			// margin to reuse. Repeat only the rails, never its list marker.
			if y > 0 && margin.source == s.margins[y-1].source {
				rail := strings.TrimSpace(s.page.rail.Text)
				for x := range margin.columns {
					if cell, ok := band.CellAt(x, 0); ok && cell.Content() != rail {
						band.Fill(grid.Area(x, 0, 1, 1), grid.Style{})
					}
				}
			}
		}
		if margin.columns < width {
			row := s.rows[y]
			row.Content.Draw(view, row.Offset, y)
		}
	}
}

func (s *markdownSection) Rows(width int) []text.Row {
	s.page.layout(width)
	if s.rows != nil {
		return text.CloneRows(s.rows)
	}
	rows := s.page.doc.RowSequence(width)
	out := make([]text.Row, s.end-s.start)
	for i := range out {
		out[i] = rows.At(s.start + i).Clone()
	}
	return out
}

// Oolong's grid pads each physical row to the column boundaries. A value
// split by that padding is no longer one searchable or copyable string.
// Ask the same Markdown block for its labeled records when the grid wraps.
func (s *markdownSection) tableRows(top int) []text.Row {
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
func (p *markdownPage) tableColumns(line text.Line) int {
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

func (p *markdownPage) tableFields(rows []text.Row) []text.Line {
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
			case len(record) == 0 || used+factColumnGap+size > width:
				record = append(record, text.Row{Content: slices.Clip(field)})
				used = size
			default:
				last := &record[len(record)-1]
				// Keep short fields on tab stops where space permits.
				space := text.TabStop - used%text.TabStop
				if space < factColumnGap {
					space += text.TabStop
				}
				if used+space+size > width {
					space = factColumnGap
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
