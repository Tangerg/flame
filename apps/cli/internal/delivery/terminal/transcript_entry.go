package terminal

import (
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

type transcriptEntryID uint64

const transcriptEntryInset = 2

// One Runtime block may also emit separate image entries. Positions in a
// particular transcript window are not stable across a Session refresh.
type entryOrigin struct {
	run, block string
	part       int
}

type transcriptEntry struct {
	content  grid.Drawable
	document *content.StreamDocument
	origin   entryOrigin
	settled  bool
	nativeID base.BlockID
}

func (e *transcriptEntry) disclosure() entryDisclosure {
	switch block := e.content.(type) {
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
	if before := e.disclosure(); next == disclosureFixed || before == disclosureFixed || next == before {
		return false
	}
	switch block := e.content.(type) {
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

func (t *transcriptEntry) HeightForWidth(width int) int {
	contentWidth, _ := t.geometry(width)
	return t.content.HeightForWidth(contentWidth)
}

func (t *transcriptEntry) Draw(view grid.View) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	contentWidth, inset := t.geometry(width)
	if inset == 0 {
		t.content.Draw(view)
		return
	}
	t.content.Draw(view.Sub(grid.Area(inset, 0, contentWidth, height)))
}

func (t *transcriptEntry) Rows(width int) []text.Row {
	height := t.HeightForWidth(width)
	rows := make([]text.Row, height)
	copyable, ok := t.content.(text.Projector)
	if !ok {
		return rows
	}
	contentWidth, inset := t.geometry(width)
	copied := copyable.Rows(contentWidth)
	for index := range min(height, len(copied)) {
		rows[index] = copied[index]
		rows[index].Offset = layout.Sum(rows[index].Offset, inset)
	}
	return rows
}

func (t *transcriptEntry) geometry(width int) (contentWidth, inset int) {
	if width <= transcriptEntryInset {
		return max(width, 1), 0
	}
	return width - transcriptEntryInset, transcriptEntryInset
}

func copyableRowsText(rows []text.Row) string {
	var copied strings.Builder
	for index, row := range rows {
		if index > 0 {
			copied.WriteString(row.Separator())
		}
		copied.WriteString(strings.TrimRight(row.Content.String(), " "))
	}
	return strings.TrimRight(copied.String(), "\n")
}
