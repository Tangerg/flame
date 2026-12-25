package tool

import "fmt"

type FailureKind string

const (
	FailureRejected         FailureKind = "tool_rejected"
	FailureExecution        FailureKind = "tool_failed"
	FailureChildRunCanceled FailureKind = "child_run_canceled"
	FailureCanceled         FailureKind = "tool_canceled"
	// The call may have taken effect. No later event of its Run can tell.
	FailureUnknown FailureKind = "outcome_unknown"
)

func (f FailureKind) Valid() bool {
	switch f {
	case FailureRejected, FailureExecution, FailureChildRunCanceled, FailureCanceled, FailureUnknown:
		return true
	default:
		return false
	}
}

// Failure is how a call ended without a success. The reason belongs to what
// decided it: the call's result, the person who denied it or the end of its Run.
type Failure struct {
	Kind FailureKind
	// Detail is why nobody knows the outcome. Nothing else records that.
	Detail string
}

func (f Failure) Validate() error {
	switch {
	case !f.Kind.Valid():
		return fmt.Errorf("tool: unknown failure kind %q", f.Kind)
	case f.Detail != "" && f.Kind != FailureUnknown:
		return fmt.Errorf("tool: %s has its reason elsewhere", f.Kind)
	default:
		return nil
	}
}
