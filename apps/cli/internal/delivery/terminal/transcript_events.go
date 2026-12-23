package terminal

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func acceptsTextPreview(snapshot conversation.SessionSnapshot, runID, itemID string) bool {
	for _, block := range snapshot.Transcript {
		if block.ID == itemID {
			return false
		}
	}
	run, ok := snapshot.RunByID(runID)
	return ok && run.Status == protocol.RunStatusRunning
}

// Only carry unfinished previews within a single watch. Other commits (including
// a sibling finishing) replace the session window without restarting the output.
func (t *transcriptView) retainPreviews(snapshot conversation.SessionSnapshot, previous *transcriptView, ended string) error {
	for key, live := range t.tools {
		old, ok := previous.tools[key]
		if !ok || old.previewID == "" || old.previewID == ended {
			continue
		}
		from, to := old.block.rows[old.index], &live.block.rows[live.index]
		to.log, to.call.Output = from.log, from.call.Output
		live.offset, live.previewID, live.frozen = old.offset, old.previewID, old.frozen
		t.tools[key] = live
		live.block.refresh(to)
		t.projectEntry(live.id)
	}
	for _, id := range previous.content.BlockIDs() {
		entry := previous.entries[id]
		old := entry.stream
		if old == nil || old.previewID == ended || !acceptsTextPreview(snapshot, entry.origin.run, entry.origin.block) {
			continue
		}
		if err := t.preview(protocol.PreviewDelta{
			RunID: entry.origin.run, ItemID: entry.origin.block, PreviewID: old.previewID,
			Channel: old.channel, Offset: "0", Text: old.block.source,
		}); err != nil {
			return err
		}
		live := t.textStreams[conversation.BlockKey(entry.origin.run, entry.origin.block)]
		live.frozen = old.frozen
	}
	return nil
}

func (t *transcriptView) hasPreview(id string) bool {
	for _, tool := range t.tools {
		if tool.previewID == id {
			return true
		}
	}
	for _, live := range t.textStreams {
		if live.previewID == id {
			return true
		}
	}
	return false
}

func (t *transcriptView) preview(delta protocol.PreviewDelta) error {
	key := conversation.BlockKey(delta.RunID, delta.ItemID)
	if delta.Channel == "stdout" || delta.Channel == "stderr" {
		live, ok := t.tools[key]
		if !ok || live.frozen {
			return nil
		}
		if live.previewID == "" {
			live.previewID = delta.PreviewID
		}
		if live.previewID != delta.PreviewID || delta.Offset != strconv.Itoa(live.offset) {
			live.frozen = true
		} else {
			live.block.appendOutput(live.index, delta.Text)
			live.offset += len(delta.Text)
			t.projectEntry(live.id)
		}
		t.tools[key] = live
		return nil
	}
	if delta.Channel != "text" && delta.Channel != "summary" {
		return nil
	}
	live := t.textStreams[key]
	if live == nil {
		if delta.Offset != "0" {
			return nil
		}
		kind := conversation.BlockAssistant
		if delta.Channel == "summary" {
			kind = conversation.BlockReasoning
		}
		if err := t.begin(conversation.Block{ID: delta.ItemID, RunID: delta.RunID, Kind: kind, Status: conversation.BlockStatusRunning}); err != nil {
			return err
		}
		live = t.textStreams[key]
		live.previewID, live.channel = delta.PreviewID, delta.Channel
	}
	if live.frozen || live.previewID != delta.PreviewID || live.channel != delta.Channel {
		return nil
	}
	if delta.Offset != strconv.Itoa(live.offset) {
		live.frozen = true
		return nil
	}
	if err := live.document.Append([]byte(delta.Text)); err != nil {
		return err
	}
	live.offset += len(delta.Text)
	return live.prepare(live.document.Snapshot())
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
	live.entry = &transcriptEntry{content: live.block, stream: live, origin: entryOrigin{run: block.RunID, block: block.ID}}
	live.entry.gap = t.leadingGap(live.entry, t.content.Len())
	if err := live.prepare(live.document.Snapshot()); err != nil {
		return err
	}
	live.id = t.place(live.entry, liveEntry)
	t.textStreams[key] = live
	return nil
}

func (live *liveText) prepare(snapshot content.SourceSnapshot) error {
	// The next frame inherits the reader's folding choice. Only the owner is
	// mutable, so later input cannot change rows already published to Oolong.
	next := *live.block
	next.streaming = !snapshot.Final()
	prepared := snapshot.Prepare(context.Background(), func(ctx context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		next.setSource(ctx, source)
		return &transcriptEntry{content: &next, gap: live.entry.gap}, next.diagnostic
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
