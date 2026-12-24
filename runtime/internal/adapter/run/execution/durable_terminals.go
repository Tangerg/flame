package execution

import (
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	scoperun "github.com/Tangerg/scope/agent/run"
)

// Exited is the transition. A draining parent can reap a child in the
// same append, leaving only its unresolved effects in the inspection.
func (i *interactionSession) terminalFacts(change treeChange) ([]runs.ExecutorEvent, []*managedDelegateCall, error) {
	exits := change.records[scoperun.Exited]()
	if len(exits) == 0 {
		return nil, nil, nil
	}
	unknown, err := i.unknownExecutionEffects(change.after.inspection)
	if err != nil {
		return nil, nil, err
	}
	var facts []runs.ExecutorEvent
	var children []*managedDelegateCall
	for _, exit := range exits {
		if exit.Process != i.rootID {
			i.state.mu.Lock()
			managed := i.state.delegateChildren[exit.Process]
			i.state.mu.Unlock()
			if managed == nil || managed.projected() {
				continue
			}
			children = append(children, managed)
		}
		process, found := change.before.inspection.Process(exit.Process)
		if !found {
			return nil, nil, fmt.Errorf("execution: process %s exited without a committed start", exit.Process)
		}
		duration := i.segmentClock.duration(process.StartedAt, exit.At)
		member := i.executorMember(exit.Process)
		fact, err := i.terminalFact(exit.Process, exit.Termination, unknown, duration)
		if err != nil {
			return nil, nil, err
		}
		facts = append(facts, runs.ExecutorEvent{Member: member, Payload: fact})
	}
	return facts, children, nil
}

// Scope exits a terminated process while its Unknown Effects stay Unknown, so the
// Run is lost unless a classified model failure already decided it. A
// cancellation abandons every model reply in flight, so only an Effect outside a
// model call leaves a canceled subtree's outcome unknown.
func (i *interactionSession) terminalFact(processID scoperun.ProcessID, termination scoperun.Termination, unknown []unresolvedExecutionEffect, duration time.Duration) (runs.SegmentEnded, error) {
	cancellation, canceled := cancellationFromTermination(termination)
	unresolvedBeyondModel := slices.ContainsFunc(unknown, func(pending unresolvedExecutionEffect) bool {
		return processID.Contains(pending.id.Process) && pending.modelCallID == ""
	})
	if canceled && !unresolvedBeyondModel {
		return runs.NewCancellationEnded(cancellation, duration), nil
	}
	effects, loss, err := i.unresolvedEvidence(processID, unknown, unresolvedCause{cause: run.UnresolvedAtTermination})
	if err != nil {
		return runs.SegmentEnded{}, err
	}
	if loss != "" {
		var ending run.Ending = run.Lost{Loss: run.Loss{Reason: loss}}
		if classified, found := i.modelFailures.lookup(processID); found && i.lifetime.execution.Err() == nil {
			ending = run.Failed{Failure: classified}
		}
		return runs.NewSegmentEnded(ending, duration).WithUnresolvedEffects(effects), nil
	}
	return runs.NewSegmentEnded(i.endingForProcess(processID, termination), duration), nil
}
