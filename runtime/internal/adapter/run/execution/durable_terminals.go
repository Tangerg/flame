package execution

import (
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) terminalFacts(tree scoperun.Log) ([]runs.ExecutorEvent, []*managedDelegateCall, error) {
	inspection, err := i.logCache.inspect(tree)
	if err != nil {
		return nil, nil, err
	}
	var facts []runs.ExecutorEvent
	var children []*managedDelegateCall
	unknown, err := i.unknownExecutionEffects(inspection)
	if err != nil {
		return nil, nil, err
	}
	for _, snapshot := range inspection.Processes {
		if !snapshot.Status.Terminal() {
			continue
		}
		if snapshot.ID != tree.Root {
			i.state.mu.Lock()
			managed := i.state.delegateChildren[snapshot.ID]
			i.state.mu.Unlock()
			if managed == nil || managed.projected() {
				continue
			}
			children = append(children, managed)
		}
		duration := i.segmentClock.duration(snapshot.StartedAt, snapshot.FinishedAt)
		member := i.executorMember(snapshot.ID)
		fact, err := i.terminalFact(snapshot.ID, snapshot.Termination, unknown, duration)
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
		return processID.Contains(pending.id.Process) && !pending.modelCall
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
