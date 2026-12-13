package terminal

import (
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
	if mouse.Button != input.ButtonLeft {
		t.cancelPress(mouse)
		return
	}
	switch mouse.Action {
	case input.MouseDown:
		point, _ := t.selection.Range()
		id, ok := t.nativeEntries[point.Content]
		offset := point.Position.Line
		if !ok || !t.selectPointerEntry(id) {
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

func (t *transcriptView) ensureSelection() {
	first := t.firstEntry()
	if t.selected != nil && *t.selected >= first && *t.selected < first+blockOffset(t.content.Len()) {
		return
	}
	if t.content.Len() == 0 {
		t.selected = nil
		return
	}
	if !t.scroll.FollowingEnd() && t.selectVisibleEdge(true) {
		return
	}
	t.selected = new(first + blockOffset(t.content.Len()-1))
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
	id, ok := t.nativeEntries[first]
	if ok {
		t.selection.Clear()
		t.setSelectedEntry(id, visibleSelection)
	}
	return ok
}

func (t *transcriptView) moveTurn(direction int) bool {
	t.ensureSelection()
	if t.selected == nil {
		return false
	}
	start := slices.Index(t.order, *t.selected)
	for i := start + direction; i >= 0 && i < len(t.order); i += direction {
		id := t.order[i]
		entry := t.entries[id]
		if _, user := entry.content.(*userMessageBlock); user && t.history.root(entry.origin.run) {
			t.selectEntry(id)
			break
		}
	}
	return true
}

func (t *transcriptView) isSelected(id transcriptEntryID) bool {
	return t.selected != nil && *t.selected == id
}

func (t *transcriptView) moveSelection(delta int) bool {
	if t.content.Len() == 0 || delta == 0 {
		return false
	}
	t.ensureSelection()
	first := t.firstEntry()
	last := first + blockOffset(t.content.Len()-1)
	next := *t.selected
	switch {
	case delta < 0 && next > first:
		next--
	case delta > 0 && next < last:
		next++
	case delta > 0:
		t.Follow()
		return true
	default:
		return true
	}
	t.selectEntry(next)
	return true
}

func (t *transcriptView) selectFirst() bool { return t.selectAt(0) }

func (t *transcriptView) selectLast() bool { return t.selectAt(t.content.Len() - 1) }

func (t *transcriptView) selectAt(index int) bool {
	if t.content.Len() == 0 {
		return false
	}
	t.selectEntry(t.firstEntry() + blockOffset(index))
	return true
}

type selectionSource uint8

const (
	keyboardSelection selectionSource = iota + 1
	visibleSelection
)

func (t *transcriptView) selectEntry(id transcriptEntryID) {
	t.setSelectedEntry(id, keyboardSelection)
}

func (t *transcriptView) selectPointerEntry(id transcriptEntryID) bool {
	if _, ok := t.entries[id]; !ok {
		return false
	}
	t.setSelectedEntry(id, visibleSelection)
	return true
}

func (t *transcriptView) setSelectedEntry(id transcriptEntryID, source selectionSource) {
	if _, ok := t.entries[id]; !ok {
		return
	}
	t.selected = &id
	if source == keyboardSelection {
		t.selection.Clear()
	}
	t.Element().Invalidate()
	if source == keyboardSelection {
		t.revealSelected()
	}
}

func (t *transcriptView) revealSelected() {
	if t.selected != nil {
		t.content.RevealBlock(t.entries[*t.selected].nativeID)
	}
}

func (t *transcriptView) selectedBlock() grid.Drawable {
	if t.selected == nil {
		return nil
	}
	return t.entries[*t.selected].content
}

func (t *transcriptView) selectedDisclosure() entryDisclosure {
	block, ok := t.selectedBlock().(expandableBlock)
	if !ok || !block.Expandable() {
		return disclosureFixed
	}
	if block.Expanded() {
		return disclosureExpanded
	}
	return disclosureCollapsed
}

func (t *transcriptView) toggleSelected() bool {
	return t.setSelectedExpanded(t.selectedDisclosure() == disclosureCollapsed)
}

func (t *transcriptView) setSelectedExpanded(expanded bool) bool {
	block, ok := t.selectedBlock().(expandableBlock)
	if ok && block.Expandable() && block.Expanded() != expanded {
		block.SetExpanded(expanded)
		t.projectEntry(*t.selected)
		t.revealSelected()
	}
	return true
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
	top, height, ok := layout.Extent(t.entries[*t.selected].nativeID)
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

func (t *transcriptView) selectedReaderTarget() (readerTarget, bool) {
	if t.selected == nil {
		t.ensureSelection()
	}
	return t.readerTargetForSelected()
}

func (t *transcriptView) readerTargetForSelected() (readerTarget, bool) {
	if t.selected == nil {
		return readerTarget{}, false
	}
	entry := t.entries[*t.selected]
	if entry == nil || entry.content == nil {
		return readerTarget{}, false
	}
	return readerTargetForBlock(entry.content, t.readerWidth())
}

func (t *transcriptView) readerWidth() int {
	return max(t.content.Layout().Width()-transcriptEntryInset, minimumCopyWidth)
}

func readerTargetForBlock(block grid.Drawable, width int) (readerTarget, bool) {
	switch tool := block.(type) {
	case *toolBlock:
		return readerTarget{document: tool.readerDocument(), source: tool}, true
	case *toolGroupBlock:
		return readerTarget{document: tool.readerDocument(), source: tool}, true
	case *markdownBlock:
		expanded := *tool
		expanded.SetExpanded(true)
		block = &expanded
	}
	copyable, ok := block.(text.Projector)
	if !ok {
		return readerTarget{}, false
	}
	value := copyableRowsText(copyable.Rows(width))
	if strings.TrimSpace(value) == "" {
		return readerTarget{}, false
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
	return readerTarget{document: readerDocument{
		Title:    title,
		Sections: []toolSection{{Style: toolSectionCode, Text: value}},
	}}, true
}
