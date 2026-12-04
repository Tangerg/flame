package goal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/goalworkflow"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
)

type Reason struct {
	code        goalworkflow.GoalReasonCode
	runOutcome  runoutcome.Kind
	explanation string
}

func (r Reason) Code() goalworkflow.GoalReasonCode { return r.code }
func (r Reason) IsNone() bool                      { return r.code == "" }

func (r Reason) RunOutcome() (runoutcome.Kind, bool) {
	return r.runOutcome, r.code == goalworkflow.GoalReasonRunNotCompleted
}

func (r Reason) Explanation() (string, bool) {
	return r.explanation, r.code == goalworkflow.GoalReasonBlockedByModel
}

func (r Reason) validateFor(status Status) error {
	if status == StatusActive || status == StatusComplete {
		if r != (Reason{}) {
			return fmt.Errorf("%w: %s Goal must not carry a stop reason", ErrInvalid, status)
		}
		return nil
	}
	if r.code != goalworkflow.GoalReasonRunNotCompleted && r.runOutcome != "" {
		return fmt.Errorf("%w: reason %q must not carry a Run outcome", ErrInvalid, r.code)
	}
	if r.code != goalworkflow.GoalReasonBlockedByModel && r.explanation != "" {
		return fmt.Errorf("%w: reason %q must not carry an explanation", ErrInvalid, r.code)
	}
	switch status {
	case StatusPaused:
		if r.code.PausesWithoutOutcome() {
			return nil
		}
		if r.code != goalworkflow.GoalReasonRunNotCompleted {
			return fmt.Errorf("%w: reason %q cannot pause a Goal", ErrInvalid, r.code)
		}
		if !r.runOutcome.Unsuccessful() {
			return fmt.Errorf("%w: reason %q requires an unsuccessful Run outcome", ErrInvalid, r.code)
		}
	case StatusBlocked:
		if r.code != goalworkflow.GoalReasonBlockedByModel {
			return fmt.Errorf("%w: reason %q cannot block a Goal", ErrInvalid, r.code)
		}
		if r.explanation == "" {
			return ErrBlockExplanationRequired
		}
		if r.explanation != strings.TrimSpace(r.explanation) {
			return fmt.Errorf("%w: block explanation has surrounding whitespace", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: %s cannot carry a stop reason", ErrInvalid, status)
	}
	return nil
}
