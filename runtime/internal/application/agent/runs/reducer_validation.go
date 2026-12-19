package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

func (p reduction) validate(expected run.State) error {
	if p.commit != nil {
		if len(p.events) == 0 {
			return fmt.Errorf("%w: durable write has no events", errReducerInvariant)
		}
		if p.commit.Run != nil && p.commit.Run.State() != expected {
			return fmt.Errorf("%w: Run state %q, want %q", errReducerInvariant, p.commit.Run.State(), expected)
		}
	}
	opening, terminal := false, false
	for i, event := range p.events {
		if event == nil {
			return fmt.Errorf("%w: reduction[%d] has no event", errReducerInvariant, i)
		}
		if err := event.validate(); err != nil {
			return fmt.Errorf("%w: %T: %w", errReducerInvariant, event, err)
		}
		if _, started := event.(SegmentStarted); started {
			if i != 0 {
				return fmt.Errorf("%w: segment opened mid-batch", errReducerInvariant)
			}
			opening = true
		}
		if event.Kind().Terminal() {
			if opening || i != len(p.events)-1 {
				return fmt.Errorf("%w: misplaced terminal event at index %d", errReducerInvariant, i)
			}
			terminal = true
		}
	}
	if terminal != (expected != run.Running) || terminal && (p.commit == nil || p.commit.Run == nil) {
		return fmt.Errorf("%w: terminal projection does not match %q", errReducerInvariant, expected)
	}
	return nil
}
