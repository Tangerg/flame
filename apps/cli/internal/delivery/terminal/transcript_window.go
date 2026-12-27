package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

func (t *transcriptView) restoreReading(previous *transcriptView, source *transcriptEntry) *transcriptEntry {
	var replacement *transcriptEntry
	retained := make(map[entryOrigin]base.BlockID, previous.content.Len())
	for _, id := range previous.content.BlockIDs() {
		if origin := previous.entries[id].origin; origin.block != "" {
			retained[origin] = id
		}
	}
	searching := previous.search.Query() != ""
	targets := make(map[base.BlockID]base.BlockID, len(retained))
	for _, id := range t.content.BlockIDs() {
		current := t.entries[id]
		oldID, found := retained[current.origin]
		if found {
			targets[oldID] = id
			old := previous.entries[oldID]
			if old == source {
				replacement = current
			}
			if previous.isSelected(oldID) && previous.keepsSelection() {
				t.content.SetCurrent(id)
				if t.content.BlockIndex(id) < t.content.Len()-1 {
					previous.holdPageForAppend()
				}
			}
			if state := old.foldState(); !state.automatic() {
				changed := current.setDisclosure(state)
				if _, tool := current.content.(*toolBlock); tool && searching {
					changed = current.searchFolds(true) || changed
				}
				if changed {
					t.projectEntry(id)
				}
				continue
			}
		}
		if searching && current.searchFolds(true) {
			t.projectEntry(id)
		}
	}
	t.search.Restore(t.content, previous.search.Capture(previous.content), targets)
	t.search.selectAfterScan = previous.search.selectAfterScan
	t.search.preview = previous.search.preview
	t.search.preview.remap(targets)
	return replacement
}

func snapshotTranscriptEntry(entry *transcriptEntry) *transcriptEntry {
	return entry.showing(snapshotTranscriptBlock(entry.content))
}

func snapshotTranscriptBlock(block grid.Drawable) grid.Drawable {
	switch value := block.(type) {
	case *toolBlock:
		// Freeze the presentation before publication so drawing and search cannot
		// observe a later change to a live tool call.
		return value.view()
	case *userMessageBlock:
		copied := *value
		return &copied
	case *markdownBlock:
		copied := *value
		return &copied
	case *inlineImage:
		return value.Image
	default:
		return block
	}
}

func (t *transcriptView) resetWindow() {
	if t.content != nil {
		t.content.Close()
	}
	view := kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Key: "conversation-window", KeepCompleted: t.retain,
			Retired: t.retire, Gesture: t.handleGesture,
		},
		Scope: searchedTheme(t.theme).Scope(),
	})
	t.surface, t.content = view, view.Controller()
	t.scroll, t.selection = t.content.Scroll(), t.content.Selection()
	view.Element().SetFocusable(func() bool { return false })
	if t.pane != nil {
		t.mount(t.pane)
	}
}
