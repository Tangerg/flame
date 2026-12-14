package terminal

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
)

type trackedQuestion struct {
	runID string
	id    base.BlockID
	block *questionBlock
}

func (t *transcriptView) revealAnsweredQuestion(block conversation.Block) bool {
	key := conversation.BlockKey(block.RunID, block.ID)
	tracked, pending := t.pendingQuestions[key]
	if !pending || block.Question == nil || !block.Question.Answered() {
		return false
	}
	tracked.block.setQuestion(*block.Question)
	t.projectEntry(tracked.id)
	t.content.Complete(tracked.id)
	delete(t.pendingQuestions, key)
	return true
}

func (t *transcriptView) finishPendingQuestions(runID string) {
	for key, question := range t.pendingQuestions {
		if runID != "" && question.runID != runID {
			continue
		}
		t.content.Complete(question.id)
		delete(t.pendingQuestions, key)
	}
}

func (t *transcriptView) reconcilePendingQuestions(interrupts []conversation.Interrupt) error {
	open := make(map[string]struct{}, len(interrupts))
	for _, interrupt := range interrupts {
		question, ok := interrupt.(conversation.Question)
		if !ok {
			continue
		}
		key := conversation.BlockKey(question.RunID, question.ItemID)
		if _, pending := t.pendingQuestions[key]; !pending {
			return fmt.Errorf("terminal transcript: open question block %s has no pending presentation", question.ItemID)
		}
		open[key] = struct{}{}
	}
	for key, question := range t.pendingQuestions {
		if _, remainsOpen := open[key]; remainsOpen {
			continue
		}
		t.content.Complete(question.id)
		delete(t.pendingQuestions, key)
	}
	return nil
}
