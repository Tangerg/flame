package execution

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

// Exited is the transition. A draining parent can reap a child in the
// same append, leaving only its unresolved effects in the inspection.
func (i *interactionSession) terminalFacts(change treeChange) ([]runs.ExecutorEvent, []*managedDelegateCall, error) {
	exits := change.records[scoperun.Exited]()
	if len(exits) == 0 {
		return nil, nil, nil
	}
	unknown, err := i.unknownToolCalls(change.after.inspection)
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
		ended := runs.NewSegmentEnded(i.endingForProcess(exit.Process, exit.Termination), duration)
		facts = append(facts, runs.ExecutorEvent{Member: i.executorMember(exit.Process), Payload: ended.WithUnknownCalls(unknown)})
	}
	return facts, children, nil
}
