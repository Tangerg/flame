package terminal

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func (t *transcriptView) appendCompleted(block conversation.Block) error {
	if block.Kind == conversation.BlockTool {
		_, err := t.placeTool(block, settledEntry)
		return err
	}
	rendered, err := t.present(block)
	if err != nil {
		return err
	}
	t.sealToolGroup()
	for part, item := range rendered {
		t.place(t.newEntry(item, entryOrigin{run: block.RunID, block: block.ID, part: part}), settledEntry)
	}
	return nil
}

func (t *transcriptView) echoPrompt(message authoring.Message) {
	block := conversation.Block{Kind: conversation.BlockUser, Text: message.Text, UserPrompt: message.Text, CreatedAt: time.Now()}
	for _, file := range message.Attachments {
		block.Attachments = append(block.Attachments, file.Attachment)
	}
	if err := t.appendCompleted(block); err != nil {
		t.Append(presentError(t.Theme, err.Error()))
	}
	if !t.Focused() {
		t.content.ClearCurrent()
	}
	t.page.Open(t.lastPrompt())
}

func (t *transcriptView) endTurn(runID string) {
	run := t.history[runID]
	if run == nil {
		return
	}
	if block := newOutcomeBlock(t.blockPresentation, run); block != nil {
		t.sealToolGroup()
		t.place(t.newEntry(block, entryOrigin{run: run.ID, block: outcomeOrigin}), settledEntry)
	}
}

func (t *transcriptView) beginTool(block conversation.Block) error {
	key := conversation.BlockKey(block.RunID, block.ID)
	if _, exists := t.tools[key]; exists {
		return fmt.Errorf("terminal transcript: tool block %s started twice", block.ID)
	}
	if _, exists := t.textStreams[key]; exists {
		return fmt.Errorf("terminal transcript: block %s is already a live text block", block.ID)
	}
	live, err := t.placeTool(block, liveEntry)
	if err != nil {
		return err
	}
	t.tools[key] = live
	return nil
}

func (t *transcriptView) placeTool(block conversation.Block, state transcriptEntryState) (liveTool, error) {
	if block.Tool == nil {
		return liveTool{}, fmt.Errorf("terminal transcript: tool block %s has no call", block.ID)
	}
	groupable := groupableTool(*block.Tool)
	if group := t.activeToolGroup; groupable && group != nil && group.runID == block.RunID {
		index := group.block.add(*block.Tool)
		group.block.rows[index].expanded = t.details
		t.projectEntry(group.id)
		return liveTool{toolEntry: group, index: index}, nil
	}

	t.sealToolGroup()
	tool := newToolBlock(t.blockPresentation, *block.Tool)
	if t.details {
		tool.fold(disclosureExpanded)
	}
	entry := &toolEntry{runID: block.RunID, block: tool}
	if groupable {
		state = liveEntry
		t.activeToolGroup = entry
	}
	entry.id = t.place(t.newEntry(tool, entryOrigin{run: block.RunID, block: block.ID}), state)
	return liveTool{toolEntry: entry}, nil
}

func (t *transcriptView) sealToolGroup() {
	group := t.activeToolGroup
	t.activeToolGroup = nil
	if group != nil && !group.block.running() {
		t.content.Complete(group.id)
	}
}

func (t *transcriptView) showAwaitedDecisions(interrupts []conversation.Interrupt) {
	for key, live := range t.tools {
		row := &live.block.rows[live.index]
		if awaiting := awaitedFromUser(interrupts, live.runID, key, row.call); row.answered || row.awaiting != awaiting {
			row.awaiting, row.answered = awaiting, false
			live.block.refresh(row)
			t.projectEntry(live.id)
		}
	}
}

func (t *transcriptView) showAnswered() {
	for _, live := range t.tools {
		if row := &live.block.rows[live.index]; row.awaiting != "" {
			row.answered = true
			live.block.refresh(row)
			t.projectEntry(live.id)
		}
	}
}

const awaitingApproval = "approval"

// awaitedFromUser names what a tool needs from the user. An approval points at
// its tool; a question is an item of its own beside the tool that asked it.
func awaitedFromUser(interrupts []conversation.Interrupt, runID, key string, call conversation.ToolCall) string {
	for _, interrupt := range interrupts {
		switch request := interrupt.(type) {
		case conversation.Approval:
			if conversation.BlockKey(request.RunID, request.ItemID) == key {
				return awaitingApproval
			}
		case conversation.Question:
			asking := call.AsksUser()
			if request.Asker != nil {
				asking = call.Origin == protocol.ToolMCP
			}
			if request.RunID == runID && asking {
				return "your answer"
			}
		case conversation.PlanReview:
			if request.RunID == runID && call.Builtin() == builtin.ExitPlanMode {
				return "your review"
			}
		}
	}
	return ""
}

func (t *transcriptView) liveEntry() *transcriptEntry {
	var latest base.BlockID
	for _, stream := range t.textStreams {
		latest = max(latest, stream.id)
	}
	for _, tool := range t.tools {
		latest = max(latest, tool.id)
	}
	return t.entries[latest]
}

func (t *transcriptView) liveActivity() string {
	entry := t.liveEntry()
	if entry == nil {
		return statusWorking
	}
	label := statusWorking
	switch block := entry.content.(type) {
	case *markdownBlock:
		label = "writing"
	case *toolBlock:
		for _, row := range slices.Backward(block.rows) {
			if row.call.Status == conversation.ToolRunning {
				label = strings.TrimSpace(row.call.Summary)
				switch {
				case groupableTool(row.call) || row.call.Builtin().Category() == builtin.CategoryEdit:
					label = row.label
				case label == "":
					label = "using " + row.label
				}
				break
			}
		}
	}
	if !t.history.root(entry.origin.run) {
		return "subagent · " + label
	}
	return label
}

func (t *transcriptView) present(block conversation.Block) ([]grid.Drawable, error) {
	presentation := t.blockPresentation
	presentation.prompter = t.history.prompter(block.RunID)
	presentation.image = t.presentImage
	rendered, err := presentation.present(block)
	if !t.history.root(block.RunID) && block.Status != conversation.BlockStatusIncomplete {
		for _, item := range rendered {
			if message, ok := item.(*markdownBlock); ok {
				message.foldReport()
			}
		}
	}
	return rendered, err
}

func (p blockPresentation) present(block conversation.Block) ([]grid.Drawable, error) {
	var present func(blockPresentation, conversation.Block) []grid.Drawable
	switch block.Kind {
	case conversation.BlockUser:
		present = presentUser
	case conversation.BlockAssistant:
		present = presentReply
	case conversation.BlockQuestion:
		present = presentQuestionRecord
	case conversation.BlockTool:
		if block.Tool == nil {
			return nil, fmt.Errorf("terminal transcript: tool block %s has no call", block.ID)
		}
		return []grid.Drawable{newToolBlock(p, *block.Tool)}, nil
	case conversation.BlockNotice:
		present = presentNotice
	default:
		return nil, fmt.Errorf("terminal transcript: no presenter for block kind %q", block.Kind)
	}
	return presentSafely(present, p, block)
}

func presentSafely(presenter func(blockPresentation, conversation.Block) []grid.Drawable, presentation blockPresentation, block conversation.Block) (rendered []grid.Drawable, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("terminal transcript: presenter for %q panicked: %v", block.Kind, recovered)
		}
	}()
	return presenter(presentation, block), nil
}
