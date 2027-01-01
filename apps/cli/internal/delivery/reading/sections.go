package reading

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// sections lays out each block of a document on its own. A table can change its
// text when its columns wrap, and a block keeps its own search and selection
// coordinates.
type sections struct {
	body           kit.Stack
	previous       *sections
	doc            *markdown.Snapshot
	blocks         []section
	width          int
	cjk            bool
	rule, rail     text.Span
	boxes          [2]text.Span
	heading, label grid.Style
}

func newSections(look *Look, doc *markdown.Snapshot, previous *sections) *sections {
	blocks := doc.Blocks()
	page := &sections{
		doc:    doc,
		body:   make(kit.Stack, len(blocks)),
		blocks: make([]section, len(blocks)),
		rule:   text.Span{Text: look.Theme.Glyphs.Rule, Style: look.Theme.Divider, BreakBefore: true},
		rail:   text.Span{Text: " " + look.Theme.Glyphs.Vertical.String() + " ", Style: look.Theme.Divider, BreakBefore: true},
		boxes: [2]text.Span{
			{Text: look.document.Glyphs.Unchecked + " ", Style: look.document.Marker},
			{Text: look.document.Glyphs.Checked + " ", Style: look.document.Marker},
		},
		heading: look.Theme.Strong,
		label:   look.Theme.Muted,
	}
	for i, block := range blocks {
		page.blocks[i] = section{page: page, block: block}
		page.body[i] = &page.blocks[i]
	}
	// An unmeasured update has no rows to reuse. Do not retain a chain
	// of earlier snapshots if several deltas arrive before the next draw.
	if previous != nil && previous.width > 0 && previous.doc != doc {
		page.previous = previous
	}
	return page
}

type section struct {
	page       *sections
	block      markdown.Block
	start, end int
	tables     []*table
	rows       []text.Row
	margins    []margin
}

// The last shared row may belong to a table or paragraph still growing.
// Only keep sections that end before it.
func (p *sections) keep(width int) int {
	previous := p.previous
	p.previous = nil
	if previous == nil || previous.width != width {
		return 0
	}
	shared := text.SharedRows(previous.doc.RowSequence(width), p.doc.RowSequence(width))
	kept := 0
	for i := range min(len(previous.blocks), len(p.blocks)) {
		prior := &previous.blocks[i]
		if prior.end >= shared {
			break
		}
		s := &p.blocks[i]
		s.start, s.end = prior.start, prior.end
		s.tables, s.rows, s.margins = prior.tables, prior.rows, prior.margins
		kept++
	}
	return kept
}

// Include the gap with the block it introduces. Only the whole document
// knows which quotation rails continue through that gap.
func (p *sections) layout(width int) {
	if width == p.width {
		return
	}
	p.width = width
	kept := p.keep(width)
	top := 0
	if kept > 0 {
		top = p.blocks[kept-1].end
	}
	for i := kept; i < len(p.blocks); i++ {
		s := &p.blocks[i]
		s.start = top
		height := s.block.HeightForWidth(width)
		if height > 0 && top > 0 && s.block.BlankBefore() {
			top++
		}
		s.end = top + height
		s.rows, s.margins = s.reflow(top)
		top = s.end
	}
}

// Heading returns the words of a block that only names what follows, and the row
// at which they stand in it. Models also write such a line in bold, which looks
// the same. A block has no heading before it is laid out.
func (s *section) Heading() (title string, row int) {
	p := s.page
	if p.width == 0 {
		return "", 0
	}
	first := s.start
	if s.start > 0 && s.block.BlankBefore() {
		first++
	}
	rows := p.doc.RowSequence(p.width)
	for i := first; i < s.end; i++ {
		part := rows.At(i)
		if part.SourceLine != 0 || part.Offset != 0 || part.Joined != (i > first) ||
			slices.ContainsFunc(part.Content, func(span text.Span) bool { return span.Style.Attr&grid.Bold == 0 }) {
			return "", 0
		}
		title += part.Gap + part.Content.String()
	}
	if strings.HasSuffix(title, "。") || strings.HasSuffix(title, ".") {
		return "", 0
	}
	return title, first - s.start
}

func (s *section) HeightForWidth(width int) int {
	s.page.layout(width)
	if s.rows != nil {
		return len(s.rows)
	}
	return s.end - s.start
}

func (s *section) Draw(view grid.View) {
	width, _ := view.Size()
	s.page.layout(width)
	if s.rows == nil {
		s.page.doc.Draw(view.Sub(grid.Area(0, -s.start, width, s.end)))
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
		row := s.rows[y]
		if margin.box.Text != "" {
			box := text.Line{margin.box}
			box.Draw(view, row.Offset-box.Width(), y)
		}
		// The blank between two rows of a table sets them apart.
		if len(row.Content) > 0 {
			for _, x := range margin.rails {
				text.Line{s.page.rail}.Draw(view, x, y)
			}
		}
		if margin.columns < width {
			row.Content.Draw(view, row.Offset, y)
		}
	}
}

func (s *section) Rows(width int) []text.Row {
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
