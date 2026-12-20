package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

func (p reduction) validate(expected run.State) error {
	if p.commit == nil || p.commit.Run == nil {
		if expected != run.Running {
			return fmt.Errorf("%w: missing %q Run boundary", errReducerInvariant, expected)
		}
		return nil
	}
	if p.commit.Run.State() != expected {
		return fmt.Errorf("%w: Run state %q, want %q", errReducerInvariant, p.commit.Run.State(), expected)
	}
	return nil
}
