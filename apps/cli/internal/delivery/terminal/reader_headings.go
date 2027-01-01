package terminal

import (
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// A headed block names the part of the document that starts at one of its rows.
type headed interface {
	Heading() (title string, row int)
}

type titledBlock struct {
	kit.Stack
	title string
}

func (b titledBlock) Heading() (string, int) { return b.title, 0 }

// headings gives the title and the row of each part of the document.
func (r *readerPane) headings(content base.TranscriptLayout) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for _, id := range r.content.BlockIDs() {
			block, ok := content.Block(id).(headed)
			if !ok {
				continue
			}
			title, row := block.Heading()
			if title == "" {
				continue
			}
			top, _, _ := content.Extent(id)
			if !yield(top-content.StartRow()+row, title) {
				return
			}
		}
	}
}

// passedHeading is the title of the part at the top of the window, once its own
// row has gone out of view.
func (r *readerPane) passedHeading() text.Line {
	content, passed := r.window.Content, ""
	top := r.window.BodyFrom - content.StartRow()
	for row, title := range r.headings(content) {
		if row == top {
			return nil
		}
		if row > top {
			break
		}
		passed = title
	}
	if passed == "" {
		return nil
	}
	return append(text.Of(r.Theme.Glyphs.Ascending+" ", r.Theme.Accent), text.Of(reading.OneLine(passed), r.Theme.Text)...)
}

func (r *readerPane) severalHeadings() bool {
	count := 0
	for range r.headings(r.window.Content) {
		if count++; count > 1 {
			return true
		}
	}
	return false
}

func (r *readerPane) toNextHeading() {
	for row := range r.headings(r.content.Layout()) {
		if row > r.scroll.Offset() {
			r.putAtTop(row)
			return
		}
	}
}

func (r *readerPane) toPreviousHeading() {
	target := 0
	for row := range r.headings(r.content.Layout()) {
		if row >= r.scroll.Offset() {
			break
		}
		target = row
	}
	r.putAtTop(target)
}

// Scroll shows the start of a range that is taller than the window.
func (r *readerPane) putAtTop(row int) { r.scroll.Reveal(row, row+r.rows) }
