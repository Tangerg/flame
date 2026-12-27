package terminal

import (
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// A table can change the projected text when its columns wrap. Give each
// Markdown block its own selection and search coordinates in the reader.
func (m *markdownBlock) readerBody() kit.Stack {
	blocks := m.doc.Blocks()
	if len(blocks) < 2 {
		return m.body()
	}
	page := &readerMarkdown{doc: m.doc, blocks: blocks, starts: make([]int, len(blocks)+1)}
	body := make(kit.Stack, len(blocks))
	for i := range blocks {
		body[i] = markdownSection{page, i}
	}
	return m.withDiagnostic(body)
}

type readerMarkdown struct {
	doc    *markdown.Snapshot
	blocks []markdown.Block
	width  int
	starts []int
}

type markdownSection struct {
	page  *readerMarkdown
	index int
}

// Include the gap with the block it introduces. Only the whole document
// knows which quotation rails continue through that gap.
func (s markdownSection) bounds(width int) (int, int) {
	p := s.page
	if p.width != width {
		top := 0
		for i, block := range p.blocks {
			height := block.HeightForWidth(width)
			if height > 0 && top > 0 && block.BlankBefore() {
				top++
			}
			top += height
			p.starts[i+1] = top
		}
		p.width = width
	}
	return p.starts[s.index], p.starts[s.index+1]
}

func (s markdownSection) HeightForWidth(width int) int {
	start, end := s.bounds(width)
	return end - start
}

func (s markdownSection) Draw(view grid.View) {
	width, _ := view.Size()
	start, end := s.bounds(width)
	s.page.doc.Draw(view.Sub(grid.Area(0, -start, width, end)))
}

func (s markdownSection) Rows(width int) []text.Row {
	start, end := s.bounds(width)
	rows := s.page.doc.RowSequence(width)
	out := make([]text.Row, end-start)
	for i := range out {
		out[i] = rows.At(start + i).Clone()
	}
	return out
}
