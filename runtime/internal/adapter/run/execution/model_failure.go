package execution

import (
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) rememberModelFailure(source scoperun.ProcessID, cause error) error {
	owner := interactionMember(source)
	if !owner.Valid() {
		return fmt.Errorf("execution: failed model process %s has no product owner", source)
	}
	i.modelFailures.record(owner, runs.ModelFailure(cause))
	return nil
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
