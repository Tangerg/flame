package conversation

import "fmt"

// InterruptDecision has no Answer before the user gives one.
type InterruptDecision struct {
	Interrupt Interrupt
	Answer    Answer
}

type InterruptDecisions []InterruptDecision

func (d InterruptDecisions) Interrupts() []Interrupt {
	items := make([]Interrupt, len(d))
	for i, decision := range d {
		items[i] = decision.Interrupt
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
