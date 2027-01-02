package runs

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (request OpenRequest) resolve(resolution run.InterruptResolution, stamp transcript.DecisionStamp) (transcript.Replacement, error) {
	if request.Approval != nil {
		answer := resolution.Approval()
		if answer == nil {
			return transcript.Replacement{}, errors.New("approval response is required")
		}
		return request.Item.ResolveToolApproval(*answer, stamp)
	}
	answer := resolution.Question()
	if answer == nil {
		return transcript.Replacement{}, errors.New("question response is required")
	}
	return request.Item.AnswerQuestion(*answer, stamp)
}

func (o OpenInterrupt) answer(resolution run.InterruptResolution, approval *ApprovalPrompt) InterruptAnswer {
	return InterruptAnswer{MemberID: o.MemberID, WaitID: o.WaitID, Resolution: resolution, Approval: approval}
}

// Recovery has the committed Items even when the original command is gone.
func (p Pending) settledAnswers(sessionID identity.SessionID, items map[identity.ItemID]transcript.Item) ([]InterruptAnswer, error) {
	ordered, err := p.requestItems(sessionID, items)
	if err != nil {
		return nil, err
	}
	answers := make([]InterruptAnswer, len(ordered))
	for i, item := range ordered {
		open := p.record.Interrupts[i]
		resolution, err := settledItemResolution(item)
		if err != nil {
			return nil, fmt.Errorf("runs: accepted continuation item %q: %w", item.ID(), err)
		}
		if resolution.Type() != open.Type() {
			return nil, fmt.Errorf("runs: accepted continuation item %q has a resolution of another kind", item.ID())
		}
		var approval *ApprovalPrompt
		if open.Approval != nil {
			prompt, err := open.Approval.promptFor(item)
			if err != nil {
				return nil, err
			}
			approval = &prompt
		}
		answers[i] = open.answer(resolution, approval)
	}
	return answers, nil
}

func settledItemResolution(item transcript.Item) (run.InterruptResolution, error) {
	if question, ok := item.Question(); ok {
		if !question.Answered() {
			return run.InterruptResolution{}, errors.New("question item is not answered")
		}
		if question.Review != nil {
			return run.NewPlanReviewAnswer(*question.Review.Decision)
		}
		if question.Declined {
			return run.NewQuestionRefusal(), nil
		}
		return run.NewQuestionAnswer(question.Answers)
	}
	call, ok := item.ToolCall()
	if !ok || call.Approval == nil {
		return run.InterruptResolution{}, errors.New("approval item has no accepted resolution")
	}
	return run.NewApprovalAnswer(*call.Approval)
}
