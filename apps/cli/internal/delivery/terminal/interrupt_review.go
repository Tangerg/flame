package terminal

import (
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type interruptReview struct {
	decisions         conversation.InterruptDecisions
	current           int
	submissionFailure string
	// A closed form leaves its entries here by item. They need not add up to an
	// answer yet.
	approvals      map[string]approvalEntry
	questionnaires map[string]*questionnaire
}

// heldReviews are the ones whose requests still wait while another session or
// the dashboard is on the page, by session.
type heldReviews map[string]*interruptReview

func (h heldReviews) hold(review *interruptReview) {
	h[review.decisions[0].Interrupt.Target().SessionID] = review
}

// open goes on with the held review of these requests, or starts one.
func (h heldReviews) open(interrupts []conversation.Interrupt) (*interruptReview, error) {
	review, err := newInterruptReview(interrupts)
	if err != nil {
		return nil, err
	}
	session := interrupts[0].Target().SessionID
	held := h[session]
	delete(h, session)
	if held == nil || !conversation.InterruptsEqual(held.decisions.Interrupts(), interrupts) {
		return review, nil
	}
	if held.completed() {
		held.Back()
	}
	return held, nil
}

func newInterruptReview(items []conversation.Interrupt) (*interruptReview, error) {
	if err := conversation.ValidateInterrupts(items); err != nil {
		return nil, err
	}
	decisions := make(conversation.InterruptDecisions, len(items))
	for index, item := range items {
		decisions[index].Interrupt = conversation.CloneInterrupt(item)
	}
	return reviewOf(decisions), nil
}

// answeredReview has every decision, ready to be sent.
func answeredReview(decisions conversation.InterruptDecisions) *interruptReview {
	review := reviewOf(decisions.Clone())
	review.current = len(decisions)
	return review
}

func reviewOf(decisions conversation.InterruptDecisions) *interruptReview {
	return &interruptReview{
		decisions: decisions, approvals: make(map[string]approvalEntry), questionnaires: make(map[string]*questionnaire),
	}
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
