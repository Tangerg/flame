package goal

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
)

// Usage counts the Runs that a Goal has finished and adds up their model calls.
type Usage struct {
	Runs int
	modelcall.Summary
}

func (u Usage) validate() error {
	if u.Runs < 0 {
		return errors.New("goal: Run count must not be negative")
	}
	if u.Runs == 0 && u.Summary != (modelcall.Summary{}) {
		return errors.New("goal: empty usage carries spending")
	}
	return u.Summary.Validate()
}
