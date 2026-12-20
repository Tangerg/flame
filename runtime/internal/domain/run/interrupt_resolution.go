package run

import (
	"errors"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
)

type InterruptResolution struct {
	question *QuestionAnswer
	approval *approval.Resolution
}

type QuestionAnswer struct {
	answers [][]string
	review  *plan.Decision
}

func NewPlanReviewAnswer(decision plan.Decision) (InterruptResolution, error) {
	if err := decision.Validate(); err != nil {
		return InterruptResolution{}, err
	}
	return InterruptResolution{question: &QuestionAnswer{review: &decision}}, nil
}

func (q QuestionAnswer) Review() *plan.Decision {
	if q.review == nil {
		return nil
	}
	return new(*q.review)
}

func NewQuestionAnswer(answers [][]string) (InterruptResolution, error) {
	if len(answers) == 0 {
		return InterruptResolution{}, errors.New("interrupt: question answer requires fields")
	}
	owned := make([][]string, len(answers))
	for index, values := range answers {
		owned[index] = append([]string(nil), values...)
	}
	return InterruptResolution{question: &QuestionAnswer{answers: owned}}, nil
}

func NewApprovalAnswer(answer approval.Resolution) (InterruptResolution, error) {
	if !answer.Decision().Valid() {
		return InterruptResolution{}, errors.New("interrupt: approval answer requires a decision")
	}
	return InterruptResolution{approval: new(answer)}, nil
}

func (r InterruptResolution) Type() InterruptType {
	if r.question != nil {
		return InterruptQuestion
	}
	if r.approval != nil {
		return InterruptApproval
	}
	return ""
}

func (r InterruptResolution) Question() *QuestionAnswer {
	if r.question == nil {
		return nil
	}
	return new(*r.question)
}

func (r InterruptResolution) Approval() *approval.Resolution {
	if r.approval == nil {
		return nil
	}
	return new(*r.approval)
}

func (q QuestionAnswer) Answers() [][]string {
	answers := make([][]string, len(q.answers))
	for index, values := range q.answers {
		answers[index] = slices.Clone(values)
	}
	return answers
}
