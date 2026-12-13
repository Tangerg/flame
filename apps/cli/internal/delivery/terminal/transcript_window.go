package terminal

import (
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

func (t *transcriptView) restoreReading(previous *transcriptView) {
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
		if previous.isSelected(oldID) {
			t.selected = new(id)
		}
		if t.scroll.FollowingEnd() && !previous.scroll.FollowingEnd() {
			if top, _, ok := layout.Extent(old.nativeID); ok {
				offset := max(0, layout.StartRow()+previous.scroll.Offset()-top)
				t.scroll.Reveal(offset, offset+max(previous.viewport.Value(), 1)-1)
			}
		}
		before, wasExpandable := old.content.(expandableBlock)
		after, isExpandable := current.content.(expandableBlock)
		if wasExpandable && isExpandable && before.Expandable() && after.Expandable() && before.Expanded() != after.Expanded() {
			after.SetExpanded(before.Expanded())
			t.projectEntry(id)
		}
	}
	if query := previous.search.worker.query; query != "" {
		t.search.worker.Find(t.content, query)
	}
}

func snapshotTranscriptEntry(entry *transcriptEntry) *transcriptEntry {
	return &transcriptEntry{content: snapshotTranscriptBlock(entry.content)}
}

func snapshotToolBlock(block *toolBlock) *toolBlock {
	copied := *block
	copied.call = block.call.Clone()
	copied.body = slices.Clone(block.body)
	copied.readerDocumentObservers = readerDocumentObservers{}
	return &copied
}

func snapshotTranscriptBlock(block grid.Drawable) grid.Drawable {
	switch value := block.(type) {
	case *toolBlock:
		return snapshotToolBlock(value)
	case *toolGroupBlock:
		copied := *value
		copied.readerDocumentObservers = readerDocumentObservers{}
		copied.tools = make([]*toolBlock, len(value.tools))
		for index, tool := range value.tools {
			copied.tools[index] = snapshotToolBlock(tool)
		}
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
	if err := t.group.Set(scene.Item{Element: view.Element()}); err != nil {
		panic(err)
	}
}
