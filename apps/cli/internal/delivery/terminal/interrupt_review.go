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

func (i *interruptReview) Current() (conversation.Interrupt, bool) {
	if i.current < 0 || i.current >= len(i.decisions) {
		return nil, false
	}
	return conversation.CloneInterrupt(i.decisions[i.current].Interrupt), true
}

func (i *interruptReview) CurrentAnswer() conversation.Answer {
	if i.current < 0 || i.current >= len(i.decisions) {
		return nil
	}
	return conversation.CloneAnswer(i.decisions[i.current].Answer)
}

func (i *interruptReview) Record(answer conversation.Answer) error {
	item, ok := i.Current()
	if !ok {
		return errors.New("interrupt review has no current item")
	}
	if err := conversation.ValidateAnswer(item, answer); err != nil {
		return err
	}
	i.decisions[i.current].Answer = conversation.CloneAnswer(answer)
	return nil
}

func (i *interruptReview) Advance() bool {
	if i.current >= len(i.decisions) || i.decisions[i.current].Answer == nil {
		return false
	}
	i.current++
	return i.current < len(i.decisions)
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
