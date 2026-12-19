package terminal

import (
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type interruptReview struct {
	decisions         conversation.InterruptDecisions
	current           int
	submissionFailure string
}

func newInterruptReview(items []conversation.Interrupt) (*interruptReview, error) {
	if err := conversation.ValidateInterrupts(items); err != nil {
		return nil, err
	}
	decisions := make(conversation.InterruptDecisions, len(items))
	for index, item := range items {
		decisions[index].Interrupt = conversation.CloneInterrupt(item)
	}
	return &interruptReview{decisions: decisions}, nil
}

// Current borrows the review's request and prior answer for a read-only projection.
func (i *interruptReview) Current() (conversation.InterruptDecision, bool) {
	if i.current == len(i.decisions) {
		return conversation.InterruptDecision{}, false
	}
	return i.decisions[i.current], true
}

func (i *interruptReview) Accept(answer conversation.Answer) error {
	decision, ok := i.Current()
	if !ok {
		return errors.New("interrupt review has no current item")
	}
	if err := conversation.ValidateAnswer(decision.Interrupt, answer); err != nil {
		return err
	}
	i.decisions[i.current].Answer = conversation.CloneAnswer(answer)
	i.current++
	return nil
}

func (i *interruptReview) Back() bool {
	if i.current <= 0 {
		return false
	}
	i.current--
	return true
}

func (i *interruptReview) completed() bool {
	return i != nil && len(i.decisions) > 0 && i.current == len(i.decisions)
}

func (i *interruptReview) ReportSubmissionFailure(err error) {
	if err == nil {
		return
	}
	i.submissionFailure = err.Error()
}

func (i *interruptReview) SubmissionFailure() string {
	return i.submissionFailure
}

func (i *interruptReview) Reviewing() bool {
	return i != nil && len(i.decisions) > 1 && i.completed()
}

func (i *interruptReview) Position() (current, total int) {
	return min(i.current+1, len(i.decisions)), len(i.decisions)
}
