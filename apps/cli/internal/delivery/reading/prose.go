package reading

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/link"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/rivo/uniseg"
)

// Keep the return to the next line short in wide windows. Code, table
// grids and logs can still use the full reading column.
const (
	proseColumns = 92
	// Whole words usually leave a few unused cells at the right edge.
	wordAllowance = 4
)

func containsCJK(s string) bool {
	return strings.ContainsFunc(s, cjkRune)
}

func cjkRune(c rune) bool {
	return c >= 0x1100 && unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func sentenceEnd(s string) bool {
	r, size := utf8.DecodeRuneInString(s)
	mark, _ := utf8.DecodeRuneInString(s[size:])
	return cjkRune(r) && unicode.Is(unicode.Sentence_Terminal, mark)
}

// Markdown projects the text without list markers or quotation bars.
// Keep the original row and the columns the document still paints.
// The box of a task stands in the place of its bullet. The rails are the lines
// of a table beside the text of the row.
type margin struct {
	source, columns int
	box             text.Span
	rails           []int
}

// reflow returns no rows if the document can draw the block itself.
func (s *section) reflow(top int) ([]text.Row, []margin) {
	p := s.page
	layout := p.doc.RowSequence(p.width)
	reflow := false
	prose := p.width > proseColumns || p.cjk && s.end-top > 1
	for i := top; i < s.end; i++ {
		row := layout.At(i)
		if row.SourceLine != 0 {
			continue
		}
		switch columns := p.tableColumns(row.Content); {
		case columns == 1 && len(row.Content) > 0:
			return nil, nil
		case columns > 1 && p.fills(row) || p.labels(row):
			reflow = true
		}
		if prose && (row.Joined || p.width > proseColumns && row.Content.Width() > proseColumns) || p.task(row) {
			reflow = true
		}
	}
	if !reflow {
		return nil, nil
	}
	rows := make([]text.Row, s.end-s.start)
	for i := range rows {
		rows[i] = layout.At(s.start + i)
	}
	out := make([]text.Row, 0, len(rows))
	margins := make([]margin, 0, len(rows))
	// Extra rows share the last source row's quotation bars.
	add := func(start, count, columns int, rails []int) {
		for i := range len(out) - len(margins) {
			margins = append(margins, margin{source: start + min(i, count-1), columns: columns, rails: rails})
		}
	}
	next := 0
	for start := 0; start < len(rows); {
		if run := p.tableRun(rows[start:]); run.rows > 0 {
			group := rows[start : start+run.rows]
			if run.fits || !run.body {
				out = append(out, group...)
				add(start, run.rows, p.width, nil)
			} else {
				laid, rails := p.layoutTable(s.readTables()[next], group[0].Offset)
				out = append(out, laid...)
				add(start, run.rows, group[0].Offset, rails)
			}
			if run.body {
				next++
			}
			start += run.rows
			continue
		}
		group := rows[start:paragraphEnd(rows, start)]
		columns, before := p.width, len(out)
		var box text.Span
		if p.task(group[0]) {
			box = group[0].Content[0]
			group[0].Content = group[0].Content[1:]
		}
		// Only Markdown uses source line numbers to distinguish code.
		// A plain prompt numbers all its lines.
		if group[0].SourceLine != 0 || !prose {
			out = append(out, group...)
		} else {
			out, columns = appendParagraph(out, group, p.width, proseColumns)
		}
		add(start, len(group), columns, nil)
		if box.Text != "" {
			margins[before].box, margins[before].columns = box, group[0].Offset
		}
		start += len(group)
	}
	return out, margins
}

// task reports a row that starts with the box of a task. A box wider than a
// bullet stays in the text.
func (p *sections) task(row text.Row) bool {
	return row.SourceLine == 0 && row.Offset > 1 && len(row.Content) > 1 &&
		slices.Contains(p.boxes[:], row.Content[0]) && text.Width(row.Content[0].Text) == 2
}

// paragraphEnd joins only soft wraps within the same indentation. The resulting
// rows feed drawing, search, selection and copy.
func paragraphEnd(rows []text.Row, start int) int {
	end := start + 1
	for end < len(rows) && rows[end].Joined && rows[end].Offset == rows[start].Offset {
		end++
	}
	return end
}

// Report how many columns of the original drawing the paragraph needs.
func appendParagraph(out, group []text.Row, width, limit int) ([]text.Row, int) {
	first := group[0]
	room := min(width-first.Offset, limit)
	if room < 4 || len(group) == 1 && first.Content.Width() <= room {
		return append(out, group...), width
	}
	line := make(text.Line, 0, len(group))
	for _, row := range group {
		if row.Gap != "" {
			space := text.Span{Text: row.Gap}
			if len(line) > 0 && len(row.Content) > 0 && line[len(line)-1].Style == row.Content[0].Style {
				space.Style = row.Content[0].Style
			}
			line = append(line, space)
		}
		line = append(line, row.Content...)
	}
	plain := line.String()
	if strings.HasPrefix(plain, " ") {
		return append(out, group...), width
	}
	if containsCJK(plain) {
		return appendProse(out, first, line, plain, room), first.Offset
	}
	room = min(width-first.Offset, limit+wordAllowance)
	if room == width-first.Offset {
		return append(out, group...), width
	}
	wrapped := line.Wrap(room)
	// A long path or identifier can use the full column instead of breaking mid-word.
	if slices.ContainsFunc(wrapped, func(w text.Wrapped) bool { return w.Joined && w.Gap == "" }) {
		return append(out, group...), width
	}
	for _, w := range wrapped {
		row := first
		row.Content, row.Joined, row.Gap = w.Line, w.Joined, w.Gap
		out = append(out, row)
	}
	return out, first.Offset
}

// Slice measures every span it receives. Pass just those on this row so
// that wrapping a long paragraph never rescans all earlier rows.
type spanWindow struct {
	line text.Line
	base int
}

func (w *spanWindow) slice(from, to int) text.Line {
	for len(w.line) > 0 && w.base+len(w.line[0].Text) <= from {
		w.base += len(w.line[0].Text)
		w.line = w.line[1:]
	}
	n := 0
	for end := w.base; end < to; n++ {
		end += len(w.line[n].Text)
	}
	return w.line[:n].Slice(from-w.base, to-w.base)
}

func asciiTokenByte(c byte) bool { return c > ' ' && c < utf8.RuneSelf }

func appendProse(rows []text.Row, row text.Row, line text.Line, plain string, width int) []text.Row {
	type place struct{ at, column int }
	var from, cut, prior, slash, soft place
	spans := spanWindow{line: line}
	emit := func(to place) {
		end := from.at + len(strings.TrimRight(plain[from.at:to.at], " "))
		row.Content = spans.slice(from.at, end)
		rows = append(rows, row)
		row.Joined = true
		row.Gap = plain[end:to.at]
		from = to
	}
	var links link.Links
	if strings.ContainsAny(plain, "/\\") {
		links = link.Detect(plain, nil)
	}
	var path link.Link
	var longPath bool
	boundary, state, x := 0, -1, 0
	for c := range line.Clusters() {
		// UAX #14 suggests breaks. Oolong owns clusters and their cell widths.
		for boundary < c.From {
			seg, _, _, next := uniseg.FirstLineSegmentInString(plain[boundary:], state)
			boundary += len(seg)
			state = next
		}
		here := place{c.From, x}
		if len(links) > 0 && c.From >= links[0].Start {
			path, links = links[0], links[1:]
			longPath = text.Width(path.Text(plain)) > width
		}
		inside := c.From > path.Start && c.From < path.End
		folder := inside && (plain[c.From-1] == '/' || plain[c.From-1] == '\\')
		if c.From == boundary || folder {
			soft = here
			if folder {
				slash = here
			}
			// A hyphen can be a legal break inside a region name or option.
			// Prefer keeping the token intact if it fits on the next row.
			token := c.From > 0 && asciiTokenByte(plain[c.From-1]) && asciiTokenByte(plain[c.From])
			if !inside && !token || folder && longPath {
				prior, cut = cut, here
			}
		}
		x += grid.ClusterWidth(c.Text)
		if x-from.column <= width || c.Text == " " || c.From == from.at {
			continue
		}
		// Give a path a row of its own when possible, then try directories.
		at := here
		for _, p := range [...]place{cut, slash, soft} {
			if p.at > from.at && x-p.column <= width {
				at = p
				break
			}
		}
		// Wait for the punctuation before moving a second character with it.
		// Otherwise the last word moves back as the next delta arrives.
		if at == cut && cut.column-prior.column == 2 && prior.column-from.column >= 4 &&
			x-prior.column <= width && sentenceEnd(plain[cut.at:]) {
			at = prior
		}
		emit(at)
	}
	emit(place{len(plain), x})
	return rows
}
