package reading

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/link"
	"github.com/Tangerg/oolong/ui/core/text"
)

const (
	// columnGap sets apart values that stand on one row.
	columnGap = 3
	// A column that is narrower, or a cell of more rows, reads worse than a
	// labeled value.
	minCellColumns = 12
	maxCellRows    = 6
)

// table has the cells of a Markdown table, which Oolong gives only as rows.
type table struct {
	head    []text.Line
	body    [][]text.Line
	columns []tableColumn
}

type tableColumn struct {
	align layout.Align
	// natural keeps every cell on one row, and floor its words and paths whole.
	natural, floor int
}

// readTables takes the tables that have a body from a layout with room for all of
// their columns.
func (s *section) readTables() []*table {
	if s.tables == nil {
		rows := s.block.Rows(math.MaxInt32)
		for start := 0; start < len(rows); {
			run := s.page.tableRun(rows[start:])
			if run.body {
				s.tables = append(s.tables, newTable(rows[start], rows[start+2:start+run.rows], s.page.rail))
			}
			start += max(run.rows, 1)
		}
	}
	return s.tables
}

// tableRun is how many of the next rows belong to one table.
type tableRun struct {
	rows       int
	body, fits bool
}

// tableRun finds a table that Oolong draws as a grid, or for lack of room as one
// labeled value on each row.
func (p *sections) tableRun(rows []text.Row) tableRun {
	first := rows[0]
	if first.SourceLine != 0 || first.Joined {
		return tableRun{}
	}
	if slices.Contains(first.Content, p.rail) {
		run, rule := tableRun{}, -1
		for run.rows < len(rows) && rows[run.rows].Offset == first.Offset && slices.Contains(rows[run.rows].Content, p.rail) {
			if p.tableColumns(rows[run.rows].Content) > 0 {
				rule, run.fits = run.rows, !p.fills(rows[run.rows])
			}
			run.rows++
		}
		if rule < 0 {
			return tableRun{}
		}
		run.body = rule < run.rows-1
		return run
	}
	if !p.labels(first) {
		return tableRun{}
	}
	run := tableRun{body: true}
	for i, row := range rows {
		blank := len(row.Content) == 0
		if row.Offset != first.Offset || !blank && !row.Joined && !p.labels(row) {
			break
		}
		if !blank {
			run.rows = i + 1
		}
	}
	return run
}

// fills reports whether the rule of a table leaves no room beside it.
func (p *sections) fills(rule text.Row) bool { return rule.Offset+rule.Content.Width() >= p.width }

// labels reports a row that Oolong starts with the heading of its value.
func (p *sections) labels(row text.Row) bool {
	return slices.ContainsFunc(row.Content, func(span text.Span) bool { return span.Text == ": " && span.Style == p.rail.Style })
}

// layoutTable fits a table between an offset and the edge of the page. Oolong
// would break words to do so, and a broken one can't be searched or copied.
// Without room for whole words, each row becomes a record. The rails are the
// columns of the lines beside text.
func (p *sections) layoutTable(t *table, offset int) (rows []text.Row, rails []int) {
	room := p.width - offset
	for _, separator := range [...]text.Span{p.rail, {Text: "  ", BreakBefore: true}} {
		if widths, fits := t.widths(room, text.Width(separator.Text)); fits {
			starts := make([]int, len(widths))
			starts[0] = offset
			for i := 1; i < len(widths); i++ {
				starts[i] = starts[i-1] + widths[i-1] + text.Width(separator.Text)
				if separator == p.rail {
					rails = append(rails, starts[i]-text.Width(separator.Text))
				}
			}
			return p.gridRows(t, gridColumns{separator, widths, starts}), rails
		}
	}
	rows = p.recordRows(t, room)
	for i := range rows {
		rows[i].Offset = offset
	}
	return rows, nil
}

// newTable reads the cells of a grid without any wraps. The blanks beside them
// tell how a column is aligned.
func newTable(head text.Row, body []text.Row, rail text.Span) *table {
	t := &table{body: make([][]text.Line, 0, len(body))}
	read := func(row text.Row) []text.Line {
		var cells []text.Line
		for rest := row.Content; ; {
			end := slices.Index(rest, rail)
			cell := rest
			if end >= 0 {
				cell = rest[:end]
			}
			cell, lead, trail := unpad(cell)
			if len(cells) == len(t.columns) {
				t.columns = append(t.columns, tableColumn{})
			}
			c := &t.columns[len(cells)]
			if lead > 0 && len(cell) > 0 && c.align != layout.Center {
				c.align = layout.End
				if trail > 0 {
					c.align = layout.Center
				}
			}
			if width := cell.Width(); width > minCellColumns {
				c.natural, c.floor = max(c.natural, width), max(c.floor, widestWord(cell))
			} else {
				c.natural = max(c.natural, width)
			}
			cells = append(cells, cell)
			if end < 0 {
				return cells
			}
			rest = rest[end+1:]
		}
	}
	t.head = read(head)
	for _, row := range body {
		t.body = append(t.body, read(row))
	}
	for i := range t.columns {
		c := &t.columns[i]
		c.floor = min(c.natural, max(c.floor, minCellColumns, c.natural/maxCellRows))
	}
	return t
}

// unpad takes the blanks that fill a column off its cell.
func unpad(cell text.Line) (content text.Line, lead, trail int) {
	blank := func(span text.Span) bool {
		return span.Style == (grid.Style{}) && strings.Trim(span.Text, " ") == ""
	}
	if len(cell) > 0 && blank(cell[0]) {
		lead, cell = len(cell[0].Text), cell[1:]
	}
	if last := len(cell) - 1; last >= 0 && blank(cell[last]) {
		trail, cell = len(cell[last].Text), cell[:last]
	}
	return cell, lead, trail
}

// widestWord measures the widest part that has to stay on one row. Chinese,
// Japanese and Korean can break between any two characters, except in a path.
func widestWord(cell text.Line) int {
	var links link.Links
	if plain := cell.String(); strings.ContainsAny(plain, "/\\") {
		links = link.Detect(plain, nil)
	}
	widest, run := 0, 0
	for c := range cell.Clusters() {
		for len(links) > 0 && c.From >= links[0].End {
			links, run = links[1:], 0
		}
		columns := grid.ClusterWidth(c.Text)
		if inside := len(links) > 0 && c.From >= links[0].Start; !inside && (columns > 1 || c.Text == " ") {
			run = 0
			continue
		}
		run += columns
		widest = max(widest, run)
	}
	return widest
}

// widths gives each column the least that it needs, and then the ones that miss
// the least what they want.
func (t *table) widths(room, separator int) ([]int, bool) {
	room -= separator * (len(t.columns) - 1)
	widths := make([]int, len(t.columns))
	var short []int
	for i, c := range t.columns {
		widths[i] = c.floor
		room -= c.floor
		if c.floor < c.natural {
			short = append(short, i)
		}
	}
	if room < 0 {
		return nil, false
	}
	missing := func(column int) int { return t.columns[column].natural - t.columns[column].floor }
	slices.SortStableFunc(short, func(a, b int) int { return cmp.Compare(missing(a), missing(b)) })
	for i, column := range short {
		grown := min(missing(column), room/(len(short)-i))
		widths[column] += grown
		room -= grown
	}
	return widths, true
}

type gridColumns struct {
	separator      text.Span
	widths, starts []int
}

func (p *sections) gridRows(t *table, columns gridColumns) []text.Row {
	rule := make(text.Line, 0, 2*len(columns.widths))
	for i, width := range columns.widths {
		if i > 0 {
			rule = append(rule, columns.separator)
		}
		rule = append(rule, text.Line{p.rule}.Fill(width)...)
	}
	rows := t.appendCells(nil, t.head, columns)
	rows = append(rows, text.Row{Content: rule, Offset: columns.starts[0]})
	previous := 1
	for i, cells := range t.body {
		before := len(rows)
		rows = t.appendCells(rows, cells, columns)
		height := len(rows) - before
		if i > 0 && (previous > 1 || height > 1) {
			rows = slices.Insert(rows, before, text.Row{})
		}
		previous = height
	}
	return rows
}

// appendCells adds one row of the table. The text of a page row goes from its
// first cell to its last. Where only the last one goes on, it is a paragraph that
// can be searched and copied as a whole.
func (t *table) appendCells(rows []text.Row, cells []text.Line, columns gridColumns) []text.Row {
	wrapped := make([][]text.Row, len(cells))
	height := 1
	for i, cell := range cells {
		wrapped[i] = wrapCell(cell, columns.widths[i])
		height = max(height, len(wrapped[i]))
	}
	above := -1
	for y := range height {
		part := func(column int) text.Row {
			if y < len(wrapped[column]) {
				return wrapped[column][y]
			}
			return text.Row{}
		}
		first, last := len(cells), -1
		for i := range cells {
			if len(part(i).Content) > 0 {
				first, last = min(first, i), i
			}
		}
		var line text.Line
		for i := first; i <= last; i++ {
			if i > first {
				line = append(line, columns.separator)
			}
			line = append(line, part(i).Content.Pad(columns.widths[i], t.columns[i].align)...)
		}
		content, lead, _ := unpad(line)
		row := text.Row{Content: content}
		if last >= 0 {
			row.Offset = columns.starts[first] + lead
		}
		if first == last && first == above {
			row.Joined, row.Gap = true, part(first).Gap
		}
		above = last
		rows = append(rows, row)
	}
	return rows
}

func wrapCell(cell text.Line, width int) []text.Row {
	if plain := cell.String(); containsCJK(plain) {
		return appendProse(nil, text.Row{}, cell, plain, width)
	}
	var rows []text.Row
	for _, wrap := range cell.Wrap(width) {
		rows = append(rows, text.Row{Content: wrap.Line, Joined: wrap.Joined, Gap: wrap.Gap})
	}
	return rows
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

// recordRows puts as many labeled values on a row as there is room for.
func (p *sections) recordRows(t *table, room int) []text.Row {
	var rows []text.Row
	previous := 0
	for i, cells := range t.body {
		var record []text.Row
		used := 0
		for column, value := range cells {
			field := p.labeled(t.head[column], value)
			size := field.Width()
			switch {
			case len(field) == 0:
				continue
			case size > room:
				record = appendTableField(record, field, room)
				used = room
			case len(record) == 0 || used+columnGap+size > room:
				record = append(record, text.Row{Content: field})
				used = size
			default:
				last := &record[len(record)-1]
				// Keep short fields on tab stops where space permits.
				space := text.TabStop - used%text.TabStop
				if space < columnGap {
					space += text.TabStop
				}
				if used+space+size > room {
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
		if i > 0 && (previous > 1 || len(record) > 1) {
			rows = append(rows, text.Row{})
		}
		rows = append(rows, record...)
		previous = len(record)
	}
	return rows
}

// labeled puts the heading ahead of its value. One that returns in every record
// needs less emphasis, but the inline styles and links in it stay.
func (p *sections) labeled(heading, value text.Line) text.Line {
	if len(heading) == 0 {
		return slices.Clone(value)
	}
	field := make(text.Line, 0, len(heading)+1+len(value))
	for _, span := range heading {
		if span.Style == p.heading && span.Link == "" {
			span.Style = p.label
		}
		field = append(field, span)
	}
	field = append(field, text.Span{Text: ": ", Style: p.label})
	return append(field, value...)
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
