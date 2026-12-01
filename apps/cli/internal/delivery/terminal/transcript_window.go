package terminal

import (
	"image"
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

func snapshotTranscriptEntry(entry *transcriptEntry) *transcriptEntry {
	return newTranscriptEntry(entry.theme, entry.glyphs, snapshotTranscriptBlock(entry.content))
}

func snapshotToolBlock(block *toolBlock) *toolBlock {
	copied := *block
	copied.call = block.call.Clone()
	copied.body = slices.Clone(block.body)
	copied.observers = readerDocumentObservers{}
	return &copied
}

func snapshotTranscriptBlock(block base.Block) base.Block {
	switch value := block.(type) {
	case *toolBlock:
		return snapshotToolBlock(value)
	case *toolGroupBlock:
		copied := *value
		copied.observers = readerDocumentObservers{}
		copied.tools = make([]*toolBlock, len(value.tools))
		for index, tool := range value.tools {
			copied.tools[index] = snapshotToolBlock(tool)
		}
		return &copied
	case *questionBlock:
		return newQuestionBlock(value.theme, value.glyphs, value.question)
	case *markdownBlock:
		copied := *value
		copied.doc.SetBlocks(value.doc.Blocks())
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
		Behavior: base.TranscriptConfig{Key: "conversation-window", MaxItems: t.retain}, Theme: t.theme, Glyphs: t.glyphs,
	})
	t.content = view.Controller()
	t.scroll, t.selection = t.content.Scroll(), t.content.Selection()
	t.scroll.SetWheel(t.wheel)
	t.scroll.ToBottom()
	t.nativeEntries = make(map[base.BlockID]transcriptEntryID)
	view.Element().SetPaint(t.Draw)
	view.Element().SetFocusable(func() bool { return false })
	if err := t.group.Set(scene.Item{Element: view.Element()}); err != nil {
		panic(err)
	}
}

func paintReadingSelection(view grid.View, from int, layout base.TranscriptLayout, selection *base.Selection, style grid.Style) {
	rectangles, err := selection.Rects(layout)
	if err != nil {
		return
	}
	for _, area := range rectangles {
		area = area.Sub(image.Pt(0, from)).Intersect(view.Visible())
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				view.MergeStyle(x, y, style)
			}
		}
	}
}

func paintReadingMatches(view grid.View, from int, matches []base.Match, current int, theme kit.Theme) {
	for index, match := range matches {
		style := theme.Selection
		if index == current {
			style = theme.Accent
		}
		for row, span := range match.Spans {
			area := grid.Area(span.Col, match.Row+row-from, span.Width, 1).Intersect(view.Visible())
			for x := area.Min.X; x < area.Max.X; x++ {
				view.MergeStyle(x, area.Min.Y, style)
			}
		}
	}
}
