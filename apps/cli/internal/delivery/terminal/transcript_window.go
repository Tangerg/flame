package terminal

import (
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

func snapshotTranscriptEntry(entry *transcriptEntry) *transcriptEntry {
	return newTranscriptEntry(entry.theme, entry.glyphs, snapshotTranscriptBlock(entry.content))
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
	if err := t.group.Set(scene.Item{Element: view.Element()}); err != nil {
		panic(err)
	}
}
