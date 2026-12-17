package terminal

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const transcriptEntryInset = 2

// One Runtime block may also emit separate image entries. Positions in a
// particular transcript window are not stable across a Session refresh.
type entryOrigin struct {
	run, block string
	part       int
}

type transcriptEntry struct {
	content grid.Drawable
	stream  *liveText
	images  *program.ImageSet
	origin  entryOrigin
}

func (e *transcriptEntry) disclosure(width int) entryDisclosure {
	state := e.foldState()
	if block, ok := e.content.(*markdownBlock); ok && block.previewRows(max(1, width-e.body(width).Left)) > 0 {
		return disclosureCollapsed
	}
	if state.automatic() || state == disclosureSearching {
		return disclosureExpanded
	}
	return state
}

func (e *transcriptEntry) foldState() entryDisclosure {
	switch block := e.content.(type) {
	case *userMessageBlock:
		return block.details
	case *markdownBlock:
		return block.details
	case *toolBlock:
		if block.expandable() {
			if block.expanded {
				return disclosureExpanded
			}
			return disclosureCollapsed
		}
	}
	return disclosureFixed
}

func (e *transcriptEntry) setDisclosure(next entryDisclosure) bool {
	if before := e.foldState(); next == disclosureFixed || before == disclosureFixed || next == before {
		return false
	}
	switch block := e.content.(type) {
	case *userMessageBlock:
		block.details = next
	case *markdownBlock:
		block.details = next
	case *toolBlock:
		block.expanded = next == disclosureExpanded
	}
	return true
}

var (
	_ grid.Drawable  = (*transcriptEntry)(nil)
	_ text.Projector = (*transcriptEntry)(nil)
)

func (t *transcriptEntry) body(width int) kit.Indent {
	inset := transcriptEntryInset
	if width <= inset {
		inset = 0
	}
	return kit.Indent{Body: t.content, Left: inset}
}

func (t *transcriptEntry) HeightForWidth(width int) int { return t.body(width).HeightForWidth(width) }
func (t *transcriptEntry) Draw(view grid.View) {
	width, _ := view.Size()
	t.body(width).Draw(view)
}
func (t *transcriptEntry) Rows(width int) []text.Row { return t.body(width).Rows(width) }
