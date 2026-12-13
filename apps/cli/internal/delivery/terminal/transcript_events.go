package terminal

import (
	"context"
	"fmt"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (t *transcriptView) Apply(event conversation.Event) error {
	return t.apply("", event)
}

func (t *transcriptView) ApplyRunEvent(envelope conversation.RunEvent) error {
	if started, ok := envelope.Event.(conversation.SegmentStarted); ok {
		t.history.Observe(started.Run)
	}
	return t.apply(envelope.RunID, envelope.Event)
}

func (t *transcriptView) apply(runID string, event conversation.Event) error {
	switch e := event.(type) {
	case conversation.BlockStarted:
		if e.Block.Kind == conversation.BlockAssistant || e.Block.Kind == conversation.BlockReasoning {
			return t.begin(e.Block)
		}
		if e.Block.Kind == conversation.BlockTool {
			return t.beginTool(e.Block)
		}
		t.sealToolGroup()
	case conversation.BlockDelta:
		key := conversation.BlockKey(runID, e.BlockID)
		if _, live := t.tools[key]; live {
			return t.deltaTool(key, e)
		}
		return t.delta(key, e)
	case conversation.ToolArgumentsDelta, conversation.RunProgress:
	case conversation.BlockCompleted:
		return t.complete(e.Block)
	case conversation.SegmentFinished:
		if e.Run.Status == protocol.RunStatusFinished {
			t.settleRun(runID)
		} else if len(e.Interrupts) != 0 {
			t.sealToolGroup()
		}
	}
	return nil
}

func (t *transcriptView) begin(block conversation.Block) error {
	key := conversation.BlockKey(block.RunID, block.ID)
	if _, exists := t.textStreams[key]; exists {
		return fmt.Errorf("terminal transcript: text block %s started twice", block.ID)
	}
	if _, exists := t.tools[key]; exists {
		return fmt.Errorf("terminal transcript: block %s is already a live tool", block.ID)
	}
	t.sealToolGroup()
	speaker := t.history.Speaker(block)
	document, err := content.NewStreamDocument(content.StreamConfig{})
	if err != nil {
		return err
	}
	live := &liveText{document: document, block: newMarkdownBlock(t.theme, t.look, speaker, block.Kind)}
	if err := document.Append([]byte(block.Text)); err != nil {
		return err
	}
	if err := t.prepareLiveText(live); err != nil {
		return err
	}
	live.id = t.place(live.block, liveEntry)
	t.entries[live.id].origin = entryOrigin{run: block.RunID, block: block.ID}
	t.textStreams[key] = live
	return nil
}

func (t *transcriptView) delta(key string, delta conversation.BlockDelta) error {
	live, ok := t.textStreams[key]
	if !ok {
		return fmt.Errorf("terminal transcript: delta for inactive text block %s", delta.BlockID)
	}
	if delta.Text == "" {
		return fmt.Errorf("terminal transcript: stream text block %s: empty delta", delta.BlockID)
	}
	if err := live.document.Append([]byte(delta.Text)); err != nil {
		return fmt.Errorf("terminal transcript: stream text block %s: %w", delta.BlockID, err)
	}
	if err := t.prepareLiveText(live); err != nil {
		return err
	}
	return nil
}

func (t *transcriptView) prepareLiveText(live *liveText) error {
	// The next frame inherits the reader's folding choice. Only the owner is
	// mutable, so later input cannot change rows already published to Oolong.
	next := *live.block
	prepared := live.document.Snapshot().Prepare(context.Background(), func(ctx context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		next.setSource(ctx, source)
		return &transcriptEntry{content: &next}, nil
	})
	if err := live.document.Accept(prepared); err != nil {
		return err
	}
	*live.block = next
	if entry := t.entries[live.id]; entry != nil {
		if err := t.content.Replace(entry.nativeID, live.document.Current().Body); err != nil {
			return err
		}
	}
	return nil
}

func (t *transcriptView) deltaTool(key string, delta conversation.BlockDelta) error {
	live, ok := t.tools[key]
	if !ok {
		return fmt.Errorf("terminal transcript: delta for inactive tool block %s", delta.BlockID)
	}
	for _, tracked := range live.blocks {
		tracked.block.AppendOutput(delta.Text)
		t.projectEntry(tracked.id)
	}
	return nil
}

func (t *transcriptView) complete(block conversation.Block) error {
	key := conversation.BlockKey(block.RunID, block.ID)
	if _, live := t.textStreams[key]; live {
		return t.completeStream(block)
	}
	if block.Kind == conversation.BlockTool && t.completeLiveTool(block) {
		return nil
	}
	if block.Kind == conversation.BlockQuestion && t.revealAnsweredQuestion(block) {
		return nil
	}
	return t.appendCompleted(block)
}

func (t *transcriptView) completeStream(block conversation.Block) error {
	key := conversation.BlockKey(block.RunID, block.ID)
	live, ok := t.textStreams[key]
	if !ok {
		return fmt.Errorf("terminal transcript: completion for inactive text block %s", block.ID)
	}
	if err := live.document.End(nil); err != nil {
		return err
	}
	if err := t.prepareLiveText(live); err != nil {
		return err
	}
	if block.Text != live.block.source {
		live.block.setSource(context.Background(), block.Text)
	}
	t.finishMarkdown(live.id, live.block)
	delete(t.textStreams, key)
	for index, image := range block.Images {
		id := t.append(t.presentImage(image))
		t.entries[id].origin = entryOrigin{run: block.RunID, block: block.ID, part: index + 1}
	}
	return nil
}

func (t *transcriptView) completeLiveTool(block conversation.Block) bool {
	key := conversation.BlockKey(block.RunID, block.ID)
	live, ok := t.tools[key]
	if !ok {
		return false
	}
	selectedCollapsed := false
	for _, tracked := range live.blocks {
		selectedCollapsed = t.mutateTrackedTool(tracked, func(tool mutableToolBlock) { tool.Update(block) }) || selectedCollapsed
	}
	if selectedCollapsed {
		t.revealSelected()
	}
	if live.group != nil {
		t.finishToolGroupIfReady(live.group)
	} else {
		for _, id := range live.ids {
			t.settleEntry(id)
		}
	}
	delete(t.tools, key)
	if len(live.blocks) == 0 {
		return false
	}
	return true
}

func (t *transcriptView) rejectLivePresentation() {
	for id, live := range t.textStreams {
		if err := live.document.End(context.Canceled); err != nil {
			panic(err)
		}
		if err := t.prepareLiveText(live); err != nil {
			panic(err)
		}
		t.finishMarkdown(live.id, live.block)
		delete(t.textStreams, id)
	}
	t.sealToolGroup()
	for id, live := range t.tools {
		if live.group != nil {
			t.settleEntry(live.group.id)
		} else {
			for _, blockID := range live.ids {
				t.settleEntry(blockID)
			}
		}
		delete(t.tools, id)
	}
	t.finishPendingQuestions("")
}

func (t *transcriptView) settleRun(runID string) {
	t.finishPendingQuestions(runID)
	if t.activeToolGroup != nil && t.activeToolGroup.runID == runID {
		t.sealToolGroup()
	}
}
