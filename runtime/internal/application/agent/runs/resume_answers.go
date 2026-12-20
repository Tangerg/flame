package runs

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
)

func settleResumeAnswers(
	interrupts []transcript.Interrupt,
	items map[identity.ItemID]transcript.Item,
	responses []ResumeResponse,
	stamps map[identity.ItemID]transcript.DecisionStamp,
) ([]transcript.Replacement, error) {
	open := make(map[identity.ItemID]transcript.Interrupt, len(interrupts))
	for _, interrupt := range interrupts {
		open[interrupt.ItemID] = interrupt
	}
	settled := make(map[identity.ItemID]transcript.Replacement, len(responses))
	for _, response := range responses {
		request, found := open[response.ItemID]
		if !found {
			return nil, fmt.Errorf("%w: item %q", ErrInterruptNotOpen, response.ItemID)
		}
		if _, duplicate := settled[response.ItemID]; duplicate {
			return nil, fmt.Errorf("%w: duplicate response for item %q", ErrInvalidInterruptResponse, response.ItemID)
		}
		change, err := settleResumeAnswer(items[request.ItemID], request.Prompt, response, stamps[response.ItemID])
		if err != nil {
			return nil, fmt.Errorf("%w: item %q: %w", ErrInvalidInterruptResponse, response.ItemID, err)
		}
		settled[response.ItemID] = change
	}
	if len(settled) != len(interrupts) {
		return nil, fmt.Errorf("%w: responses cover %d of %d open items", ErrAnswersIncomplete, len(settled), len(interrupts))
	}
	changes := make([]transcript.Replacement, len(interrupts))
	for index, interrupt := range interrupts {
		changes[index] = settled[interrupt.ItemID]
	}
	return changes, nil
}

func settleResumeAnswer(item transcript.Item, prompt transcript.Prompt, response ResumeResponse, stamp transcript.DecisionStamp) (transcript.Replacement, error) {
	switch prompt.(type) {
	case transcript.Approval:
		answer := response.Resolution.Approval()
		if answer == nil {
			return transcript.Replacement{}, errors.New("approval response is required")
		}
		return item.ResolveToolApproval(*answer, stamp)
	case transcript.Question:
		answer := response.Resolution.Question()
		if answer == nil {
			return transcript.Replacement{}, errors.New("question response is required")
		}
		change, err := item.AnswerQuestion(*answer, stamp)
		if err == nil {
			return change, nil
		}
		index, detail := -1, err.Error()
		if field, ok := errors.AsType[*questioncontract.FieldError](err); ok {
			index, detail = field.Index, field.Cause.Error()
		}
		return transcript.Replacement{}, &QuestionAnswerError{ItemID: item.ID(), Index: index, Detail: detail}
	default:
		return transcript.Replacement{}, fmt.Errorf("unknown interrupt prompt %T", prompt)
	}
}

func (p Pending) settledAnswers(sessionID identity.SessionID, items map[identity.ItemID]transcript.Item) ([]InterruptAnswer, error) {
	answers := make([]InterruptAnswer, 0, len(p.Interrupts))
	for _, open := range p.Interrupts {
		item, found := items[open.ItemID]
		if !found {
			return nil, fmt.Errorf("runs: accepted continuation Item %q is missing", open.ItemID)
		}
		member, _ := continuationForMember(p.Continuations, open.MemberID)
		if item.ID() != open.ItemID || item.SessionID() != sessionID || item.RunID() != member.RunID {
			return nil, fmt.Errorf("runs: accepted continuation Item %q belongs to another owner", open.ItemID)
		}
		resolution, err := settledItemResolution(item)
		if err != nil {
			return nil, fmt.Errorf("runs: accepted continuation Item %q: %w", open.ItemID, err)
		}
		if resolution.Type() != open.Type() {
			return nil, fmt.Errorf("runs: accepted continuation Item %q has a resolution of another kind", open.ItemID)
		}
		var approval *ApprovalPrompt
		if open.Approval != nil {
			prompt, err := open.Approval.Prompt(item)
			if err != nil {
				return nil, err
			}
			approval = &prompt
		}
		answers = append(answers, InterruptAnswer{
			Approval:        approval,
			InterruptItemID: open.ItemID,
			MemberID:        open.MemberID,
			RequestID:       open.RequestID,
			Resolution:      resolution,
		})
	}
	return answers, nil
}

func settledItemResolution(item transcript.Item) (run.InterruptResolution, error) {
	if question, ok := item.Question(); ok {
		if !question.Answered() {
			return run.InterruptResolution{}, errors.New("question Item is not answered")
		}
		if question.Review != nil {
			return run.NewPlanReviewAnswer(*question.Review.Decision)
		}
		return run.NewQuestionAnswer(question.Answers)
	}
	call, ok := item.ToolCall()
	if !ok || call.Approval == nil {
		return run.InterruptResolution{}, errors.New("approval Item has no accepted resolution")
	}
	return run.NewApprovalAnswer(*call.Approval)
}
