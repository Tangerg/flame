package execution

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) startedChildren(change treeChange, settled *settledTree) error {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	for _, started := range change.records[scoperun.Spawned]() {
		if i.state.deployments.interactionChild(started.Program) {
			continue
		}
		call := i.state.bindings.calls[started.Process]
		if call == nil || call.launch == nil || call.launch.program != started.Program || call.launch.binding.RunID.IsZero() {
			return errors.New("execution: published child differs from its admission")
		}
		settled.started = append(settled.started, call)
		settled.fact.Children = append(settled.fact.Children, runs.ChildRunStart{
			MemberBinding: call.launch.binding, At: started.At.UTC(),
		})
	}
	return nil
}

// A child can end while the tree is parked with no Segment to receive the
// result. Only outstanding calls need to be checked when the tree resumes.
func (b runBindings) endedDelegates(inspection scoperun.TreeInspection) []*delegateCall {
	var ended []*delegateCall
	for id, call := range b.calls {
		if call.launch != nil {
			continue
		}
		if child, held := inspection.Process(id); held && !child.Status.Terminal() {
			continue
		}
		ended = append(ended, call)
	}
	slices.SortFunc(ended, func(a, b *delegateCall) int { return strings.Compare(a.start.CallID, b.start.CallID) })
	return ended
}

func (b runBindings) commit(settled *settledTree) {
	for _, call := range settled.started {
		b.members[call.child] = call.launch.binding.RunID
		call.launch = nil
	}
	for _, child := range settled.terminalChildren {
		delete(b.members, child)
	}
	for _, child := range settled.answered {
		delete(b.calls, child)
	}
}
