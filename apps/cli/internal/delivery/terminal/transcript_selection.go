package terminal

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

const minimumCopyWidth = 40

type entryDisclosure uint8

const (
	disclosureFixed entryDisclosure = iota
	disclosureCollapsed
	// A group of tools lists its calls before it shows what they returned.
	disclosureListed
	disclosureExpanded
	// Only a subagent's reply follows a short tail while it arrives. Search
	// temporarily requires all rows.
	disclosureStreaming
	disclosureStreamingSearch
	// Search releases only folds that it opened itself.
	disclosureSearching
)

func (d entryDisclosure) automatic() bool {
	return d == disclosureStreaming || d == disclosureStreamingSearch
}

func (t *transcriptView) handleGesture(g base.TranscriptGesture) {
	if g.Kind != base.TranscriptClick {
		if t.selection.Active() {
			t.copySelected()
		}
		return
	}
	if !t.isSelected(g.Block) {
		return
	}
	entry := t.entries[g.Block]
	row := g.Row - entry.lead.rows()
	if row < 0 {
		return
	}
	width := t.content.Layout().Width()
	if tool, ok := entry.content.(*toolBlock); ok {
		room := entryWidth(width, entry.subagent.depth)
		if row < tool.heading().HeightForWidth(room) {
			t.toggleSelected()
		} else if member := tool.memberAt(row, room); member >= 0 && tool.rows[member].expandable() {
			tool.rows[member].expanded = !tool.rows[member].expanded
			t.projectEntry(g.Block)
			t.page.Folded()
		} else if !tool.expanded && tool.hasLog() && t.openOutput != nil {
			t.openOutput(entry)
		}
		return
	}
	if row == entry.foldRow(width) {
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
	t.content.SetCurrent(t.content.ItemAt(t.content.Len() - 1).ID())
}

func (t *transcriptView) selectVisibleEdge(bottom bool) bool {
	if t.content.Len() == 0 {
		return false
	}
	// A replacement can receive input before its first frame. At either
	// end the entries already identify the target, even without a layout.
	var id base.BlockID
	switch {
	case bottom && t.scroll.FollowingEnd():
		id = t.content.ItemAt(t.content.Len() - 1).ID()
	case !bottom && t.scroll.Offset() == 0:
		id = t.content.FirstBlock()
	case bottom:
		_, id = t.content.Visible()
	default:
		id, _ = t.content.Visible()
	}
	if !t.content.SetCurrent(id) {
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
		id := t.content.ItemAt(i).ID()
		if _, user := t.userTurn(id); user {
			if atTop {
				t.alignTurn(id)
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
		return entry.disclosure(t.content.Layout().Width())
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
		if tool, ok := t.selectedBlock().(*toolBlock); ok && tool.grouped() && !tool.expanded {
			next = disclosureListed
		}
	}
	id := t.selectedID()
	if t.selectedDisclosure() != disclosureFixed && t.entries[id].setDisclosure(next) {
		t.projectEntry(id)
		t.revealSelected()
		t.page.Folded()
	}
	return true
}

func (e *transcriptEntry) metadata() string {
	if e == nil {
		return ""
	}
	if tools, ok := e.content.(*toolBlock); ok {
		var lines []string
		for _, row := range tools.rows {
			call := row.call
			lines = append(lines, cmp.Or(call.Command, call.Path, call.Query, call.Summary, call.Name))
		}
		return printableSource(strings.Join(lines, "\n"))
	}
	return printableSource(strings.TrimSpace(e.origin.run + " " + e.origin.block))
}

func (a *app) quoteSelection() {
	t := a.transcript
	t.ensureSelection()
	value, err := t.selectedText()
	if err != nil {
		warnFailed(a.status, "read the selection", err)
		return
	}
	a.insertQuote(value)
}

func (a *app) insertQuote(value string) {
	value = strings.TrimRight(value, "\n")
	if strings.TrimSpace(value) == "" {
		a.status.Warn("select text or a message to quote")
		return
	}
	if !a.focusPrompt() {
		return
	}
	editor := a.composer.Controller()
	start, _, selected := editor.Selection()
	if !selected {
		start = editor.Cursor()
	}
	quote := "> " + strings.ReplaceAll(value, "\n", "\n> ") + "\n"
	if start.Byte > 0 {
		quote = "\n" + quote
	}
	editor.Insert(quote)
	a.transcript.selection.Clear()
}

func (t *transcriptView) copySelected() bool {
	value, err := t.selectedText()
	if err != nil {
		if t.onCopy != nil {
			t.onCopy(err)
		}
		return true
	}
	t.copy(value)
	return true
}

func (t *transcriptView) selectedText() (string, error) {
	if t.selection.Active() {
		return t.selection.Text(t.content.Layout())
	}
	switch block := t.selectedBlock().(type) {
	case *markdownBlock:
		return printableSource(block.Source()), nil
	case *userMessageBlock:
		return printableSource(block.source), nil
	case *toolBlock:
		if block.hasLog() && len(block.rows[0].log.lines) > 0 {
			return block.rows[0].log.plainText(), nil
		}
		if changes := block.rows[0].changes(); len(changes) > 0 {
			return patchText(changes...), nil
		}
		full := *block
		full.wrapPreview = true
		return strings.TrimRight(text.JoinRows(full.Rows(t.content.Layout().Width())), "\n"), nil
	}
	value, _ := t.content.Layout().BlockText(t.selectedID())
	return strings.TrimRight(value, "\n"), nil
}

func printableSource(source string) string {
	lines := slices.Collect(text.LogicalLines(source))
	for i, line := range lines {
		lines[i] = text.Printable(line)
	}
	return strings.Join(lines, "\n")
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

// title names what is read outside its place in the conversation.
func (e *transcriptEntry) title(speaker string) string {
	switch {
	case e.subagent.task == "":
		return speaker
	case speaker == assistantSpeaker:
		return e.subagent.task
	default:
		return speaker + format.Separator + e.subagent.task
	}
}

func (e *transcriptEntry) readerTarget(width int, mode readerMode) readerTarget {
	if e == nil || e.content == nil {
		return nil
	}
	switch block := e.content.(type) {
	case *toolBlock:
		switch {
		case !block.hasLog() && mode != readerSource:
			return block.resultDocument()
		case mode == readerOutput && block.hasLog():
			return block.logDocument()
		}
	case *markdownBlock:
		if mode == readerSource {
			return readerDocument{
				Title:    e.title(assistantSpeaker) + " · Markdown",
				Sections: []toolSection{{Style: toolSectionCode, Text: block.Source()}},
				live:     block.Live(), alternate: "rendered",
			}
		}
		return readerDocument{Title: e.title(assistantSpeaker), body: block.Sections(), prose: true, live: block.Live(), alternate: "source"}
	case *userMessageBlock:
		return readerDocument{Title: e.title(block.speaker), Sections: []toolSection{{Style: toolSectionCode, Text: block.source}}}
	}
	return readerTargetForBlock(e.content, width)
}

func (t *transcriptView) readerWidth() int {
	return max(entryWidth(t.content.Layout().Width(), 0), minimumCopyWidth)
}

func readerTargetForBlock(block grid.Drawable, width int) readerTarget {
	if source, ok := block.(readerTarget); ok {
		return source
	}
	if message, ok := block.(*markdownBlock); ok {
		whole := *message
		whole.details = disclosureExpanded
		block = &whole
	}
	copyable, ok := block.(text.Projector)
	if !ok {
		return nil
	}
	value := strings.TrimRight(text.JoinRows(copyable.Rows(width)), "\n")
	if strings.TrimSpace(value) == "" {
		return nil
	}
	title := "Entry"
	switch block := block.(type) {
	case *markdownBlock:
		title = assistantSpeaker
	case *userMessageBlock:
		title = block.speaker
	case *noteBlock:
		title = block.label
	}
	return readerDocument{
		Title:    title,
		Sections: []toolSection{{Style: toolSectionCode, Text: value}},
	}
}
