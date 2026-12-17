package terminal

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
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
	live := &liveText{document: document, block: newMarkdownBlock(t.theme, t.glyphs, t.look, speaker, block.Kind)}
	if block.Kind == conversation.BlockReasoning {
		live.block.details = disclosureStreaming
		if t.search.Query() != "" {
			live.block.details = disclosureStreamingSearch
		}
	}
	if err := document.Append([]byte(block.Text)); err != nil {
		return err
	}
	if err := live.prepare(live.document.Snapshot()); err != nil {
		return err
	}
	live.id = t.place(&transcriptEntry{
		content: live.block, stream: live, origin: entryOrigin{run: block.RunID, block: block.ID},
	}, liveEntry)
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
	return live.prepare(live.document.Snapshot())
}

func (live *liveText) prepare(snapshot content.SourceSnapshot) error {
	// The next frame inherits the reader's folding choice. Only the owner is
	// mutable, so later input cannot change rows already published to Oolong.
	next := *live.block
	next.streaming = !snapshot.Final()
	prepared := snapshot.Prepare(context.Background(), func(ctx context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		next.setSource(ctx, source)
		return &transcriptEntry{content: &next}, next.diagnostic
	})
	if err := live.document.Accept(prepared); err != nil {
		return err
	}
	*live.block = next
	if live.onChange != nil {
		live.onChange()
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
		if expanded && !live.block.showingDetails() && t.Focused() && t.isSelected(live.id) {
			t.revealSelected()
		}
		if live.toolEntry != t.activeToolGroup && !live.block.running() {
			t.content.Complete(live.id)
		}
		delete(t.tools, key)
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
	if err := live.document.Finish(block.Text); err != nil {
		return err
	}
	if live.block.details.automatic() {
		live.block.details = disclosureCollapsed
		if t.keepsSelection() || block.Status == conversation.BlockStatusIncomplete {
			live.block.details = disclosureExpanded
		} else if t.search.Query() != "" {
			live.block.details = disclosureSearching
		}
	}
	if err := live.prepare(live.document.Snapshot()); err != nil {
		return err
	}
	t.finishMarkdown(live.id, live.block)
	delete(t.textStreams, key)
	for index, image := range block.Images {
		id := t.append(t.presentImage(image))
		t.entries[id].origin = entryOrigin{run: block.RunID, block: block.ID, part: index + 1}
	}
	return nil
}

func (t *transcriptView) rejectLivePresentation() {
	for id, live := range t.textStreams {
		if err := live.document.End(context.Canceled); err != nil {
			panic(err)
		}
		if live.block.details.automatic() {
			live.block.details = disclosureExpanded
		}
		if err := live.prepare(live.document.Snapshot()); err != nil {
			panic(err)
		}
		t.finishMarkdown(live.id, live.block)
		delete(t.textStreams, id)
	}
	t.sealToolGroup()
	for _, live := range t.tools {
		t.content.Complete(live.id)
	}
	clear(t.tools)
	t.finishPendingQuestions("")
}

func (t *transcriptView) settleRun(runID string) {
	t.finishPendingQuestions(runID)
	if t.activeToolGroup != nil && t.activeToolGroup.runID == runID {
		t.sealToolGroup()
	}
}
