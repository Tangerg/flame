package execution

import (
	"errors"
	"iter"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) delegateCall(parent scoperun.ProcessID, key scoperun.ChildKey) *managedDelegateCall {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	return i.state.delegateCalls[delegateCallIdentity{parentID: parent, childKey: key}]
}

func (i *interactionSession) startedDelegates(change treeChange) iter.Seq2[scoperun.Spawned, *managedDelegateCall] {
	return func(yield func(scoperun.Spawned, *managedDelegateCall) bool) {
		for _, started := range change.records[scoperun.Spawned]() {
			parent, _ := started.Process.Parent()
			key, _ := started.Process.Key()
			if managed := i.delegateCall(parent, key); managed != nil && !yield(started, managed) {
				return
			}
		}
	}
}

func (i *interactionSession) startedChildren(change treeChange) ([]runs.ChildRunPublication, error) {
	var publications []runs.ChildRunPublication
	for started, managed := range i.startedDelegates(change) {
		managed.mu.Lock()
		admission, binding := managed.admission, managed.binding
		managed.mu.Unlock()
		if !admission.Valid() || admission.ProcessID() != started.Process || admission.ProgramRef() != started.Program {
			return nil, errors.New("execution: published child differs from its admission")
		}
		publications = append(publications, runs.ChildRunPublication{Binding: binding, Outcome: runs.ChildRunStarted})
	}
	return publications, nil
}

func (i *interactionSession) bindStartedChildren(change treeChange) {
	for started, managed := range i.startedDelegates(change) {
		managed.mu.Lock()
		managed.childProcessID = started.Process
		managed.mu.Unlock()
		i.state.mu.Lock()
		i.state.delegateChildren[started.Process] = managed
		i.state.mu.Unlock()
	}
}

// refusedDelegate returns the Delegate call whose child start an Effect asked
// for. Only a refusal settles that Effect.
func (i *interactionSession) refusedDelegate(request scoperun.EffectRequest) *managedDelegateCall {
	start, found := request.Effect().ChildStart()
	if !found {
		return nil
	}
	return i.delegateCall(request.ID().Process, start.Key)
}

// abortedStart withdraws the child Run a refused start had reserved.
func (m *managedDelegateCall) abortedStart() (runs.ChildRunPublication, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return runs.ChildRunPublication{Binding: m.binding, Outcome: runs.ChildRunStartAborted}, m.admission.Valid()
}

// endedDelegates finds the calls whose child has ended and whose surviving
// parent has no result yet. A child can end while the tree is parked with no
// Segment to receive the result, so the tree answers, not the change.
func (i *interactionSession) endedDelegates(inspection scoperun.TreeInspection, retired retiredSubtrees) []*managedDelegateCall {
	i.state.mu.Lock()
	children := maps.Clone(i.state.delegateChildren)
	i.state.mu.Unlock()
	var ended []*managedDelegateCall
	for id, managed := range children {
		if child, held := inspection.Process(id); held && !child.Status.Terminal() {
			continue
		}
		if !managed.answered() && !retired.contains(managed.identity.parentID) {
			ended = append(ended, managed)
		}
	}
	slices.SortFunc(ended, func(a, b *managedDelegateCall) int { return strings.Compare(a.callID.String(), b.callID.String()) })
	return ended
}
