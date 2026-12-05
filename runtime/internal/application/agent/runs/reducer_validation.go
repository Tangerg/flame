package runs

import "fmt"

func validateReductionBatch(batch reductionBatch) error {
	if len(batch.events) == 0 {
		if batch.parkCommit != nil {
			return fmt.Errorf("%w: empty batch has a park commit", errReducerInvariant)
		}
		return nil
	}

	terminalAt, err := validateReductionEvents(batch.events)
	if err != nil {
		return err
	}
	if batch.parkCommit != nil {
		return validateParkReductionBatch(batch, terminalAt)
	}
	if terminalAt < 0 {
		return nil
	}
	combined, err := combineTerminalEventCommit(batch)
	if err != nil {
		return fmt.Errorf("%w: %w", errReducerInvariant, err)
	}
	if err := combined.Validate(); err != nil {
		return fmt.Errorf("%w: %w", errReducerInvariant, err)
	}
	return nil
}

func lifecycleReductions(reductions []reduction) int {
	count := 0
	for _, reduced := range reductions {
		switch reduced.Event.(type) {
		case SegmentStarted, SegmentFinished:
			count++
		}
	}
	return count
}

func validateReductionEvents(reductions []reduction) (terminalAt int, err error) {
	terminalAt = -1
	for i, reduced := range reductions {
		if reduced.Event == nil {
			return -1, fmt.Errorf("%w: reduction[%d] has no event", errReducerInvariant, i)
		}
		if err := reduced.Event.validate(); err != nil {
			return -1, fmt.Errorf("%w: %T: %w", errReducerInvariant, reduced.Event, err)
		}
		if _, opening := reduced.Event.(SegmentStarted); opening {
			if i != 0 {
				return -1, fmt.Errorf("%w: reduction[%d] opens a segment mid-batch", errReducerInvariant, i)
			}
			if lifecycleReductions(reductions) > 1 {
				return -1, fmt.Errorf("%w: reduction batch both opens and ends a segment", errReducerInvariant)
			}
		}
		terminal := reduced.Event.Kind().Terminal()
		if terminal {
			terminalAt = i
			if i != len(reductions)-1 {
				return -1, fmt.Errorf("%w: terminal reduction[%d] is not last", errReducerInvariant, i)
			}
		}
		if reduced.Commit == nil {
			continue
		}
		switch reduced.Commit.State {
		case StateUnchanged:
		case StateSuspend:
			return -1, fmt.Errorf("%w: reduction[%d] carries a park commit", errReducerInvariant, i)
		case StateTerminalize:
			if !terminal {
				return -1, fmt.Errorf("%w: terminal commit at reduction[%d] has no terminal event", errReducerInvariant, i)
			}
		default:
			return -1, fmt.Errorf("%w: reduction[%d] has unknown state change %q", errReducerInvariant, i, reduced.Commit.State)
		}
	}
	return terminalAt, nil
}

func validateParkReductionBatch(batch reductionBatch, terminalAt int) error {
	for i, reduced := range batch.events {
		if reduced.Commit != nil {
			return fmt.Errorf("%w: park batch event[%d] repeats a projection commit", errReducerInvariant, i)
		}
	}
	commit := batch.parkCommit
	if commit.State != StateSuspend {
		return fmt.Errorf("%w: park batch commit does not suspend the run", errReducerInvariant)
	}
	if err := commit.Validate(); err != nil {
		return fmt.Errorf("%w: %w", errReducerInvariant, err)
	}
	if terminalAt != len(batch.events)-1 {
		return fmt.Errorf("%w: park batch has no terminal boundary event", errReducerInvariant)
	}
	return nil
}
