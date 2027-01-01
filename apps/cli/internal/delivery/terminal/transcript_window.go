package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/kit"
)

func (t *transcriptView) restoreReading(previous *transcriptView, source *transcriptEntry) *transcriptEntry {
	var replacement *transcriptEntry
	retained := make(map[entryOrigin]base.BlockID, previous.content.Len())
	var echo base.BlockID
	for _, id := range previous.content.BlockIDs() {
		if origin := previous.entries[id].origin; origin.block != "" {
			retained[origin] = id
		} else if previous.ownPrompt(id) {
			echo = id
		}
	}
	searching := previous.search.Query() != ""
	targets := make(map[base.BlockID]base.BlockID, len(retained))
	for _, id := range t.content.BlockIDs() {
		current := t.entries[id]
		oldID, found := retained[current.origin]
		if !found && echo != 0 && t.ownPrompt(id) {
			// The echo gives way to the prompt that the Runtime recorded.
			oldID, found, echo = echo, true, 0
		}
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
				if tool, ok := current.content.(*toolBlock); ok {
					if before, ok := old.content.(*toolBlock); ok {
						tool.foldLike(before)
					}
					if searching {
						changed = current.searchFolds(true) || changed
					}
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
	t.page.Restore(previous.page, targets)
	if prompt := t.lastPrompt(); previous.scroll.FollowingEnd() && t.arrivedLast(prompt, targets) {
		t.page.Open(prompt)
	}
	return replacement
}

// arrivedLast reports a prompt that comes after everything that a former view
// already had.
func (t *transcriptView) arrivedLast(prompt base.BlockID, retained map[base.BlockID]base.BlockID) bool {
	for _, id := range retained {
		if id >= prompt {
			return false
		}
	}
	return prompt != 0
}

func snapshotTranscriptEntry(entry *transcriptEntry) *transcriptEntry {
	block := entry.content
	switch value := block.(type) {
	case *toolBlock:
		// Freeze the presentation before publication so drawing and search cannot
		// observe a later change to a live tool call.
		block = value.view(entry.lead.replayed)
	case *userMessageBlock:
		copied := *value
		block = &copied
	case *markdownBlock:
		copied := *value
		block = &copied
	case *inlineImage:
		block = value.Image
	}
	return entry.showing(block)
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
		Scope: reading.SearchedTheme(t.Theme).Scope(),
	})
	t.surface, t.content = view, view.Controller()
	t.scroll, t.selection = t.content.Scroll(), t.content.Selection()
	t.page = reading.NewPage(reading.PageConfig{
		Content: t.content,
		Gap:     func(id base.BlockID) int { return t.entries[id].lead.gap },
		Reply: func(id base.BlockID) bool {
			_, ok := t.entries[id].content.(*markdownBlock)
			return ok
		},
	})
	view.Element().SetFocusable(func() bool { return false })
	if t.pane != nil {
		t.mount(t.pane)
	}
}
