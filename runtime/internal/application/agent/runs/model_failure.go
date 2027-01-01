package runs

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

// ModelFailure is how a failed model call ends its Run. Whether the call ran is
// recorded with the call and is no part of the reason.
func ModelFailure(cause error) run.Failure {
	if classified, ok := errors.AsType[*run.FailureError](cause); ok {
		return run.Failure{Kind: classified.Kind, Detail: run.Diagnostic(classified), RetryAfter: classified.RetryAfter}
	}
	if call, ok := errors.AsType[*coreinvocation.Failure](cause); ok {
		cause = call.Cause
	}
	if errors.Is(cause, modelref.ErrInputTooLarge) {
		return run.Failure{Kind: run.FailureModelInputTooLarge, Detail: run.Diagnostic(cause)}
	}
	return run.Failure{Kind: run.FailureInternal, Detail: run.Diagnostic(cause)}
}
