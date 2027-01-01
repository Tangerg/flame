package run

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/question"
)

type InterruptResolution struct {
	question *QuestionAnswer
	approval *approval.Resolution
}

// QuestionAnswer has values unless the person declined, or decided on a plan.
type QuestionAnswer struct {
	values []question.Value
	review *plan.Decision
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

func NewQuestionAnswer(values []question.Value) (InterruptResolution, error) {
	if values == nil {
		return InterruptResolution{}, errors.New("run: question answer requires values")
	}
	return InterruptResolution{question: &QuestionAnswer{values: question.CloneAll(values)}}, nil
}

func NewQuestionRefusal() InterruptResolution {
	return InterruptResolution{question: &QuestionAnswer{}}
}

func NewApprovalAnswer(answer approval.Resolution) (InterruptResolution, error) {
	if !answer.Decision().Valid() {
		return InterruptResolution{}, errors.New("run: approval answer requires a decision")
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

func (q QuestionAnswer) Values() []question.Value { return question.CloneAll(q.values) }

func (q QuestionAnswer) Declined() bool { return q.values == nil && q.review == nil }
