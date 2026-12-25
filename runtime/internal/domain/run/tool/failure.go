package tool

import "fmt"

type FailureKind string

const (
	FailureInternal         FailureKind = "internal_error"
	FailureRejected         FailureKind = "tool_rejected"
	FailureExecution        FailureKind = "tool_failed"
	FailureChildRunCanceled FailureKind = "child_run_canceled"
	FailureCanceled         FailureKind = "tool_canceled"
	// The call may have taken effect. No later event of its Run can tell.
	FailureUnknown FailureKind = "outcome_unknown"
)

func (f FailureKind) Valid() bool {
	switch f {
	case FailureInternal, FailureRejected, FailureExecution, FailureChildRunCanceled, FailureCanceled, FailureUnknown:
		return true
	default:
		return false
	}
}

type Failure struct {
	Kind   FailureKind
	Detail string
	DocURL string
}

func (f Failure) Validate() error {
	if !f.Kind.Valid() {
		return fmt.Errorf("tool: unknown failure kind %q", f.Kind)
	}
	return nil
}
