package terminal

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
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
		question, isPendingQuestion := item.(*questionBlock)
		isPendingQuestion = isPendingQuestion && !question.answered()
		key := ""
		if isPendingQuestion {
			key = conversation.BlockKey(block.RunID, block.ID)
			if _, exists := t.pendingQuestions[key]; exists {
				return fmt.Errorf("terminal transcript: question block %s completed twice", block.ID)
			}
		}
		state := settledEntry
		if isPendingQuestion {
			state = liveEntry
		}
		id := t.place(&transcriptEntry{content: item, origin: entryOrigin{run: block.RunID, block: block.ID, part: part}}, state)
		if isPendingQuestion {
			t.pendingQuestions[key] = trackedQuestion{runID: block.RunID, id: id, block: question}
		}
	}
	return nil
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
		t.projectEntry(group.id)
		return liveTool{toolEntry: group, index: index}, nil
	}

	t.sealToolGroup()
	tool := newToolBlock(t.blockPresentation(), *block.Tool)
	tool.expanded = t.details
	entry := &toolEntry{runID: block.RunID, block: tool}
	if groupable {
		state = liveEntry
		t.activeToolGroup = entry
	}
	entry.id = t.place(&transcriptEntry{content: tool, origin: entryOrigin{run: block.RunID, block: block.ID}}, state)
	return liveTool{toolEntry: entry}, nil
}

func (t *transcriptView) sealToolGroup() {
	group := t.activeToolGroup
	t.activeToolGroup = nil
	if group != nil && !group.block.running() {
		t.settleEntry(group.id)
	}
}

func (t *transcriptView) SealToolGroups() { t.sealToolGroup() }

func (t *transcriptView) present(block conversation.Block) ([]grid.Drawable, error) {
	presentation := t.blockPresentation()
	presentation.Speaker = t.history.Speaker(block)
	presentation.Image = t.presentImage
	return presentation.present(block)
}

func (t *transcriptView) blockPresentation() blockPresentation {
	return blockPresentation{
		Theme: t.theme, Glyphs: t.glyphs, Look: t.look, Syntax: t.syntax,
	}
}

func (p blockPresentation) present(block conversation.Block) ([]grid.Drawable, error) {
	var present func(blockPresentation, conversation.Block) []grid.Drawable
	switch block.Kind {
	case conversation.BlockUser:
		present = presentUser
	case conversation.BlockAssistant:
		present = presentMarkdown(assistantSpeaker)
	case conversation.BlockReasoning:
		present = presentMarkdown(reasoningSpeaker)
	case conversation.BlockQuestion:
		present = presentQuestion
	case conversation.BlockTool:
		if block.Tool == nil {
			return nil, fmt.Errorf("terminal transcript: tool block %s has no call", block.ID)
		}
		return []grid.Drawable{newToolBlock(p, *block.Tool)}, nil
	case conversation.BlockNotice:
		present = presentNotice
	case conversation.BlockError:
		present = presentFailure
	default:
		return nil, fmt.Errorf("terminal transcript: no presenter for block kind %q", block.Kind)
	}
	return presentSafely(present, p, block)
}

func (t *transcriptView) presentImage(image conversation.InlineImage) grid.Drawable {
	if t.images != nil {
		return t.images.Present(t.theme, image)
	}
	return fallbackInlineImage(t.theme, image)
}

func presentSafely(presenter func(blockPresentation, conversation.Block) []grid.Drawable, presentation blockPresentation, block conversation.Block) (rendered []grid.Drawable, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("terminal transcript: presenter for %q panicked: %v", block.Kind, recovered)
		}
	}()
	return presenter(presentation, block), nil
}
