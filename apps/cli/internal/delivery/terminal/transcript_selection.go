package terminal

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const minimumCopyWidth = 40

type entryDisclosure uint8

const (
	disclosureFixed entryDisclosure = iota
	disclosureCollapsed
	disclosureExpanded
)

type transcriptPressTarget struct {
	entry  transcriptEntryID
	header bool
}

func (t *transcriptView) handleMouse(mouse input.Mouse) {
	if mouse.Action == input.MouseCancel {
		t.press.cancel()
		return
	}
	if mouse.Action == input.MouseLeave {
		return
	}
	if !mouse.Presses(input.ButtonLeft) && !mouse.Drags(input.ButtonLeft) && !mouse.Releases(input.ButtonLeft) {
		t.cancelPress(mouse)
		return
	}
	switch mouse.Action {
	case input.MouseDown:
		point, _ := t.selection.Range()
		id := t.selectedID()
		offset := point.Position.Line
		if id == 0 {
			t.press.cancel()
			return
		}
		t.press.begin(transcriptPressTarget{entry: id, header: offset == 0 && t.selectedDisclosure() != disclosureFixed})
	case input.MouseDrag:
		t.press.drag()
	case input.MouseUp:
		pressed, click := t.press.release()
		if click {
			t.selection.Clear()
		}
		if click && pressed.header && t.isSelected(pressed.entry) {
			t.toggleSelected()
		} else if !click {
			t.copySelection()
		}
	}
}

func (t *transcriptView) cancelPress(mouse input.Mouse) {
	switch mouse.Action {
	case input.MouseDown, input.MouseUp, input.MouseDrag, input.MouseCancel:
		t.press.cancel()
	}
}

func (t *transcriptView) selectedID() transcriptEntryID {
	current, _ := t.content.Current()
	return t.nativeEntries[current]
}

func (t *transcriptView) ensureSelection() {
	if t.selectedID() != 0 || len(t.order) == 0 {
		return
	}
	if !t.scroll.FollowingEnd() && t.selectVisibleEdge(true) {
		return
	}
	t.content.SetCurrent(t.entries[t.order[len(t.order)-1]].nativeID)
}

func (t *transcriptView) selectVisibleEdge(bottom bool) bool {
	layout := t.content.Layout()
	first, last := layout.Visible(layout.StartRow()+t.scroll.Offset(), t.viewport.Value())
	if first == last {
		return false
	}
	if bottom {
		first = last - 1
	}
	if !t.content.SetCurrent(first) {
		return false
	}
	t.selection.Clear()
	return true
}

func (t *transcriptView) moveTurn(direction int, atTop bool) bool {
	t.ensureSelection()
	selected := t.selectedID()
	if selected == 0 {
		return false
	}
	start := slices.Index(t.order, selected)
	view := t.content.Layout()
	if atTop {
		first, _ := view.Visible(view.StartRow()+t.scroll.Offset(), t.viewport.Value())
		if top, ok := t.nativeEntries[first]; ok {
			start = slices.Index(t.order, top)
		}
	}
	for i := start + direction; i >= 0 && i < len(t.order); i += direction {
		id := t.order[i]
		entry := t.entries[id]
		if _, user := entry.content.(*userMessageBlock); user && t.history.root(entry.origin.run) {
			t.selectEntry(id)
			if atTop {
				if row, _, ok := view.Extent(entry.nativeID); ok {
					top := row - view.StartRow()
					t.scroll.Reveal(top, top+max(0, t.viewport.Value()-1))
				}
			}
			break
		}
	}
	return true
}

func (t *transcriptView) isSelected(id transcriptEntryID) bool {
	return id != 0 && t.selectedID() == id
}

func (t *transcriptView) selectEntry(id transcriptEntryID) {
	if entry := t.entries[id]; entry != nil && t.content.SetCurrent(entry.nativeID) {
		t.selection.Clear()
		t.content.RevealBlock(entry.nativeID)
	}
}

func (t *transcriptView) revealSelected() {
	if id, ok := t.content.Current(); ok {
		t.content.RevealBlock(id)
	}
}

func (t *transcriptView) selectedBlock() grid.Drawable {
	if entry := t.entries[t.selectedID()]; entry != nil {
		return entry.content
	}
	return nil
}

func (t *transcriptView) selectedDisclosure() entryDisclosure {
	if entry := t.entries[t.selectedID()]; entry != nil {
		return entry.disclosure()
	}
	return disclosureFixed
}

func (t *transcriptView) toggleSelected() bool {
	return t.setSelectedExpanded(t.selectedDisclosure() == disclosureCollapsed)
}

func (t *transcriptView) setSelectedExpanded(expanded bool) bool {
	next := disclosureCollapsed
	if expanded {
		next = disclosureExpanded
	}
	id := t.selectedID()
	if entry := t.entries[id]; entry != nil && entry.setDisclosure(next) {
		t.projectEntry(id)
		t.revealSelected()
	}
	return true
}

func (t *transcriptView) copyMetadata() {
	entry := t.entries[t.selectedID()]
	if entry == nil {
		return
	}
	if tools, ok := entry.content.(*toolBlock); ok {
		var lines []string
		for _, row := range tools.rows {
			call := row.call
			lines = append(lines, cmp.Or(call.Command, call.Path, call.Query, call.Summary, call.Name))
		}
		t.copySource(strings.Join(lines, "\n"))
		return
	}
	t.copySource(strings.TrimSpace(entry.origin.run + " " + entry.origin.block))
}

func (t *transcriptView) copySelected() bool {
	switch block := t.selectedBlock().(type) {
	case nil:
		return true
	case *markdownBlock:
		t.copySource(block.source)
		return true
	case *userMessageBlock:
		t.copySource(block.source)
		return true
	}
	layout := t.content.Layout()
	id, _ := t.content.Current()
	top, height, ok := layout.Extent(id)
	if !ok {
		return true
	}
	t.copy(copyableRowsText(layout.Rows(top, height)))
	return true
}

func (t *transcriptView) copySource(source string) {
	lines := slices.Collect(text.LogicalLines(source))
	for i, line := range lines {
		lines[i] = text.Printable(line)
	}
	t.copy(strings.Join(lines, "\n"))
}

func (t *transcriptView) copySelection() {
	value, err := t.selection.Text(t.content.Layout())
	if err == nil {
		t.copy(value)
	}
}

func (t *transcriptView) copy(value string) {
	if value == "" {
		return
	}
	err := t.clipboard.Copy(value)
	if t.onCopy != nil {
		t.onCopy(err)
	}
}

func (t *transcriptView) readerTargetForSelected() readerTarget {
	entry := t.entries[t.selectedID()]
	if entry == nil || entry.content == nil {
		return nil
	}
	return readerTargetForBlock(entry.content, t.readerWidth())
}

func (t *transcriptView) readerWidth() int {
	return max(t.content.Layout().Width()-transcriptEntryInset, minimumCopyWidth)
}

func readerTargetForBlock(block grid.Drawable, width int) readerTarget {
	if source, ok := block.(readerTarget); ok {
		return source
	}
	if message, ok := block.(*markdownBlock); ok && message.details == disclosureCollapsed {
		expanded := *message
		expanded.details = disclosureExpanded
		block = &expanded
	}
	copyable, ok := block.(text.Projector)
	if !ok {
		return nil
	}
	value := copyableRowsText(copyable.Rows(width))
	if strings.TrimSpace(value) == "" {
		return nil
	}
	title := "Transcript entry"
	switch block := block.(type) {
	case *markdownBlock:
		title = block.speaker
	case *userMessageBlock:
		if strings.TrimSpace(block.message.Label) != "" {
			title = block.message.Label
		}
	case *kit.Entry:
		if strings.TrimSpace(block.Label) != "" {
			title = block.Label
		}
	}
	return readerDocument{
		Title:    title,
		Sections: []toolSection{{Style: toolSectionCode, Text: value}},
	}
}
