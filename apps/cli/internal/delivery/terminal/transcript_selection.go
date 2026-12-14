package terminal

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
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

func (t *transcriptView) handleGesture(g base.TranscriptGesture) {
	if g.Kind != base.TranscriptClick {
		t.copySelection()
		return
	}
	if g.Row == 0 && t.isSelected(g.Block) && t.selectedDisclosure() != disclosureFixed {
		t.toggleSelected()
	}
}

func (t *transcriptView) selectedID() base.BlockID {
	id, _ := t.content.Current()
	return id
}

func (t *transcriptView) ensureSelection() {
	if t.selectedID() != 0 || t.content.Len() == 0 {
		return
	}
	if !t.scroll.FollowingEnd() && t.selectVisibleEdge(true) {
		return
	}
	t.content.SetCurrent(t.content.BlockAt(t.content.Len() - 1))
}

func (t *transcriptView) selectVisibleEdge(bottom bool) bool {
	first, last := t.content.Visible()
	if bottom {
		first = last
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
	if first, _ := t.content.Visible(); atTop && first != 0 {
		selected = first
	}
	start := t.content.BlockIndex(selected)
	for i := start + direction; i >= 0 && i < t.content.Len(); i += direction {
		id := t.content.BlockAt(i)
		entry := t.entries[id]
		if _, user := entry.content.(*userMessageBlock); user && t.history.root(entry.origin.run) {
			if atTop {
				t.content.SetCurrent(id)
				t.selection.Clear()
				t.content.RestoreReading(base.ReadingAnchor{}, id)
			} else {
				t.selectEntry(id)
			}
			break
		}
	}
	return true
}

func (t *transcriptView) isSelected(id base.BlockID) bool {
	return id != 0 && t.selectedID() == id
}

func (t *transcriptView) selectEntry(id base.BlockID) {
	if t.content.SetCurrent(id) {
		t.selection.Clear()
		t.content.RevealBlock(id)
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
	if value, ok := t.content.Layout().BlockText(t.selectedID()); ok {
		t.copy(strings.TrimRight(value, "\n"))
	}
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
	if err != nil {
		if t.onCopy != nil {
			t.onCopy(err)
		}
		return
	}
	t.copy(value)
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
	value := strings.TrimRight(text.JoinRows(copyable.Rows(width)), "\n")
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
