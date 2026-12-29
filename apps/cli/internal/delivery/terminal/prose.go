package terminal

import (
	"iter"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/link"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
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

func (m *userMessageBlock) promptText(source string) *promptParagraph {
	return &promptParagraph{paragraph: m.paragraph(source, m.theme.Text), reflow: containsCJK(source)}
}

type promptParagraph struct {
	paragraph *kit.Paragraph
	reflow    bool
	width     int
	rows      []text.Row
}

func (p *promptParagraph) display(width int) []text.Row {
	if !p.reflow {
		return nil
	}
	if width != p.width {
		p.width = width
		lines := p.paragraph.Rows(width)
		p.rows = make([]text.Row, 0, len(lines))
		for _, group := range paragraphs(lines) {
			// A submitted line that fits can keep the layout the author typed.
			p.rows, _ = appendParagraph(p.rows, group, width, width)
		}
	}
	return p.rows
}

func (p *promptParagraph) HeightForWidth(width int) int {
	if rows := p.display(width); rows != nil {
		return len(rows)
	}
	return p.paragraph.HeightForWidth(width)
}

func (p *promptParagraph) Rows(width int) []text.Row {
	if rows := p.display(width); rows != nil {
		return text.CloneRows(rows)
	}
	return p.paragraph.Rows(width)
}

func (p *promptParagraph) Draw(view grid.View) {
	width, _ := view.Size()
	if rows := p.display(width); rows != nil {
		drawRows(view, rows)
		return
	}
	p.paragraph.Draw(view)
}

func drawRows(view grid.View, rows []text.Row) {
	visible := view.Visible()
	for y := visible.Min.Y; y < min(visible.Max.Y, len(rows)); y++ {
		rows[y].Content.Draw(view, rows[y].Offset, y)
	}
}

// Markdown projects the text without list markers or quotation bars.
// Keep the original row and the columns the document still paints.
type proseMargin struct {
	source, columns int
}

func (s *markdownSection) proseRows(top int) ([]text.Row, []proseMargin) {
	p := s.page
	layout := p.doc.RowSequence(p.width)
	reflow := false
	for i := top; i < s.end; i++ {
		row := layout.At(i)
		if row.SourceLine != 0 {
			continue
		}
		if len(row.Content) > 0 && p.tableColumns(row.Content) > 0 {
			return nil, nil
		}
		if row.Joined || p.width > proseColumns && row.Content.Width() > proseColumns {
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
	width := p.width
	out := make([]text.Row, 0, len(rows))
	var margins []proseMargin
	if slices.ContainsFunc(rows, func(row text.Row) bool { return row.Offset != 0 }) {
		margins = make([]proseMargin, 0, len(rows))
	}
	for start, group := range paragraphs(rows) {
		columns := width
		// Only Markdown uses source line numbers to distinguish code.
		// A plain prompt numbers all its lines.
		if group[0].SourceLine != 0 {
			out = append(out, group...)
		} else {
			out, columns = appendParagraph(out, group, width, proseColumns)
		}
		if margins != nil {
			// Extra rows share the last source row's quotation bars.
			for i := range len(out) - len(margins) {
				margins = append(margins, proseMargin{source: start + min(i, len(group)-1), columns: columns})
			}
		}
	}
	return out, margins
}

// Rejoin only soft wraps within the same indentation. The resulting
// rows feed drawing, search, selection and copy.
func paragraphs(rows []text.Row) iter.Seq2[int, []text.Row] {
	return func(yield func(int, []text.Row) bool) {
		for start := 0; start < len(rows); {
			end := start + 1
			for end < len(rows) && rows[end].Joined && rows[end].Offset == rows[start].Offset {
				end++
			}
			if !yield(start, rows[start:end]) {
				return
			}
			start = end
		}
	}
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
