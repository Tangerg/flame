package conversation

import (
	"fmt"
	"slices"
)

// InterruptDecision has no Answer before the user gives one.
type InterruptDecision struct {
	Interrupt Interrupt
	Answer    Answer
}

type InterruptDecisions []InterruptDecision

func (d InterruptDecision) clone() InterruptDecision {
	d.Interrupt = d.Interrupt.Clone()
	if d.Answer != nil {
		d.Answer = d.Answer.Clone()
	}
	return d
}

func (d InterruptDecision) equal(other InterruptDecision) bool {
	return d.Interrupt.Equal(other.Interrupt) && (d.Answer == nil) == (other.Answer == nil) &&
		(d.Answer == nil || d.Answer.Equal(other.Answer))
}

func (d InterruptDecisions) Clone() InterruptDecisions {
	out := make(InterruptDecisions, len(d))
	for i, decision := range d {
		out[i] = decision.clone()
	}
	return out
}

func (d InterruptDecisions) Interrupts() []Interrupt {
	items := make([]Interrupt, len(d))
	for i, decision := range d {
		items[i] = decision.Interrupt.Clone()
	}
	return items
}

func (d InterruptDecisions) Validate() error {
	if err := ValidateInterrupts(d.Interrupts()); err != nil {
		return err
	}
	for i, decision := range d {
		target, first := decision.Interrupt.Target(), d[0].Interrupt.Target()
		if target.SessionKey != first.SessionKey || target.RootRunID != first.RootRunID || target.Condition != first.Condition || target.RequestID == "" || target.Condition == "" {
			return fmt.Errorf("request %d is outside the reviewed set", i+1)
		}
		if err := decision.Interrupt.Accept(decision.Answer); err != nil {
			return fmt.Errorf("interrupt decision %d: %w", i+1, err)
		}
	}
	return nil
}

func (d InterruptDecisions) Equal(other InterruptDecisions) bool {
	return slices.EqualFunc(d, other, InterruptDecision.equal)
}
