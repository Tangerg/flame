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
		if live, ok := t.tools[key]; ok {
			live.block.appendOutput(live.index, e.Text)
			t.projectEntry(live.id)
			t.announceSelection()
			return nil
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
	live := &liveText{kind: block.Kind, document: document, block: &markdownBlock{theme: t.theme, speaker: speaker}}
	if err := document.Append([]byte(block.Text)); err != nil {
		return err
	}
	if err := t.prepareLiveText(live); err != nil {
		return err
	}
	live.id = t.place(live.block, liveEntry)
	t.history.Append(block.RunID, live.id)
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
	var next *markdownBlock
	prepared := live.document.Snapshot().Prepare(context.Background(), func(ctx context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		block := &markdownBlock{theme: t.theme, speaker: live.block.speaker}
		block.setSource(ctx, source, t.lookFor(live.kind))
		next = block
		return newTranscriptEntry(t.theme, t.glyphs, block), nil
	})
	if err := live.document.Accept(prepared); err != nil {
		return err
	}
	live.block = next
	if entry := t.entries[live.id]; entry != nil {
		entry.content = live.block
		entry.projection = live.document.Current().Body.(*transcriptEntry)
		if err := t.content.Replace(entry.nativeID, entry.projection); err != nil {
			return err
		}
	}
	return nil
}

func (t *transcriptView) complete(block conversation.Block) error {
	key := conversation.BlockKey(block.RunID, block.ID)
	if _, live := t.textStreams[key]; live {
		return t.completeStream(block)
	}
	if live, ok := t.tools[key]; ok {
		if block.Kind != conversation.BlockTool || block.Tool == nil {
			return fmt.Errorf("terminal transcript: tool block %s completed without its call", block.ID)
		}
		expanded := live.block.showingDetails()
		live.block.update(live.index, *block.Tool)
		t.projectEntry(live.id)
		if expanded && !live.block.showingDetails() && t.focused && t.isSelected(live.id) {
			t.revealSelected()
		}
		if live.toolEntry != t.activeToolGroup && !live.block.running() {
			t.settleEntry(live.id)
		}
		delete(t.tools, key)
		t.announceSelection()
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
	final := &markdownBlock{theme: t.theme, speaker: live.block.speaker}
	final.setSource(context.Background(), block.Text, t.lookFor(block.Kind))
	t.finishMarkdown(live.id, final)
	delete(t.textStreams, key)
	for _, image := range block.Images {
		id := t.append(t.presentImage(image))
		t.history.Append(block.RunID, id)
	}
	return nil
}

func (t *transcriptView) rejectLivePresentation() {
	for id, live := range t.textStreams {
		if err := live.document.End(context.Canceled); err != nil {
			panic(err)
		}
		if err := t.prepareLiveText(live); err != nil {
			panic(err)
		}
		final := &markdownBlock{theme: t.theme, speaker: live.block.speaker}
		final.setSource(context.Background(), live.document.Snapshot().Text(), t.lookFor(live.kind))
		t.finishMarkdown(live.id, final)
		delete(t.textStreams, id)
	}
	t.sealToolGroup()
	for _, live := range t.tools {
		t.settleEntry(live.id)
	}
	clear(t.tools)
	t.finishPendingQuestions("")
	t.announceSelection()
}

func (t *transcriptView) settleRun(runID string) {
	t.finishPendingQuestions(runID)
	if t.activeToolGroup != nil && t.activeToolGroup.runID == runID {
		t.sealToolGroup()
	}
	t.announceSelection()
}
