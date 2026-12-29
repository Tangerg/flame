package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

func (r reduction) validate(expected run.State) error {
	if r.commit == nil || r.commit.Run == nil {
		if expected != run.Running {
			return fmt.Errorf("%w: missing %q Run boundary", errReducerInvariant, expected)
		}
		return nil
	}
	if r.commit.Run.State() != expected {
		return fmt.Errorf("%w: Run state %q, want %q", errReducerInvariant, r.commit.Run.State(), expected)
	}
	return nil
}
