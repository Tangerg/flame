package execution

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	scoperun "github.com/Tangerg/scope/agent/run"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

func (i *interactionSession) rememberModelFailure(source scoperun.ProcessID, cause error) error {
	owner := interactionMember(source)
	if !owner.Valid() {
		return fmt.Errorf("execution: failed model process %s has no product owner", source)
	}
	i.modelFailures.record(owner, modelFailure(cause))
	return nil
}

// modelFailure is how a failed model call ends its Run. Whether the call ran is
// recorded with the call and is no part of the reason.
func modelFailure(cause error) run.Failure {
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

type interactionModelFailures struct {
	mu        sync.Mutex
	byProcess map[scoperun.ProcessID]run.Failure
}

func newInteractionModelFailures() interactionModelFailures {
	return interactionModelFailures{byProcess: make(map[scoperun.ProcessID]run.Failure)}
}

func (i *interactionModelFailures) record(processID scoperun.ProcessID, failure run.Failure) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.byProcess[processID] = failure
}

func (i *interactionModelFailures) lookup(processID scoperun.ProcessID) (run.Failure, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	failure, found := i.byProcess[processID]
	return failure, found
}

func (i *interactionModelFailures) forget(processID scoperun.ProcessID) {
	i.mu.Lock()
	delete(i.byProcess, processID)
	i.mu.Unlock()
}

func (i *interactionModelFailures) byMember() map[string]run.Failure {
	i.mu.Lock()
	defer i.mu.Unlock()
	failures := make(map[string]run.Failure, len(i.byProcess))
	for owner, failure := range i.byProcess {
		failures[owner.String()] = failure
	}
	return failures
}
