package terminal

import (
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

func (t *transcriptView) restoreReading(previous *transcriptView, source *toolBlock) *toolBlock {
	var replacement *toolBlock
	retained := make(map[entryOrigin]transcriptEntryID, len(previous.order))
	for _, id := range previous.order {
		if origin := previous.entries[id].origin; origin.block != "" {
			retained[origin] = id
		}
	}
	layout := previous.content.Layout()
	for _, id := range t.order {
		current := t.entries[id]
		oldID, found := retained[current.origin]
		if !found {
			continue
		}
		old := previous.entries[oldID]
		if old.content == source {
			replacement, _ = current.content.(*toolBlock)
		}
		if previous.isSelected(oldID) && previous.keepsSelection() {
			t.content.SetCurrent(current.nativeID)
		}
		if t.scroll.FollowingEnd() && !previous.scroll.FollowingEnd() {
			if top, _, ok := layout.Extent(old.nativeID); ok {
				offset := max(0, layout.StartRow()+previous.scroll.Offset()-top)
				t.scroll.Reveal(offset, offset+max(previous.viewport.Value(), 1)-1)
			}
		}
		if current.setDisclosure(old.disclosure()) {
			t.projectEntry(id)
		}
	}
	if query := previous.search.worker.query; query != "" {
		t.search.worker.Find(t.content, query)
	}
	return replacement
}

func snapshotTranscriptEntry(entry *transcriptEntry) *transcriptEntry {
	return &transcriptEntry{content: snapshotTranscriptBlock(entry.content)}
}

func snapshotTranscriptBlock(block grid.Drawable) grid.Drawable {
	switch value := block.(type) {
	case *toolBlock:
		copied := *value
		copied.onChange = nil
		// Rows replace their call data and sections on update. Only the row
		// slice and its lazy render caches belong to this frame.
		copied.rows = slices.Clone(value.rows)
		return &copied
	case *questionBlock:
		return newQuestionBlock(value.theme, value.glyphs, value.question)
	case *markdownBlock:
		copied := *value
		copied.cancel, copied.images = nil, nil
		return &copied
	case *terminalImageBlock:
		projection := value.view()
		return &projection
	default:
		return block
	}
}

func (t *transcriptView) resetWindow() {
	if t.content != nil {
		t.content.Close()
	}
	view := kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{Key: "conversation-window", MaxItems: t.retain}, Scope: t.theme.Scope(), Glyphs: t.glyphs,
	})
	t.surface, t.content = view, view.Controller()
	t.scroll, t.selection = t.content.Scroll(), t.content.Selection()
	t.scroll.ToBottom()
	t.nativeEntries = make(map[base.BlockID]transcriptEntryID)
	view.Element().SetPaint(t.Draw)
	view.Element().SetFocusable(func() bool { return false })
	if t.pane != nil {
		t.mount(t.pane)
	}
}
