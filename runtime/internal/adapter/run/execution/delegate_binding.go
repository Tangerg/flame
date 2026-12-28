package execution

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type delegateCallIdentity struct {
	parentID scoperun.ProcessID
	childKey scoperun.ChildKey
}

type managedDelegateCall struct {
	mu sync.Mutex

	identity           delegateCallIdentity
	target             scoperun.ProgramRef
	call               corechat.ToolCall
	arguments          tool.Arguments
	modelCallSequence  uint64
	toolCallIndex      uint32
	callID             runs.InvocationID
	admission          scoperun.ProcessAdmission
	binding            runs.ChildRunBinding
	childProcessID     scoperun.ProcessID
	parentToolFinished bool
	segmentProjected   bool
}

func (m *managedDelegateCall) markProjected() {
	m.mu.Lock()
	m.segmentProjected = true
	m.mu.Unlock()
}

func (m *managedDelegateCall) projected() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.segmentProjected
}

func (m *managedDelegateCall) answered() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.parentToolFinished
}

func (s *interactionState) projectedDelegate(processID scoperun.ProcessID) bool {
	s.mu.Lock()
	managed := s.delegateChildren[processID]
	s.mu.Unlock()
	return managed != nil && managed.projected()
}

// The child Run owns what it changed, so the call that started it has no effect
// of its own.
func (m *managedDelegateCall) toolStart() runs.ToolCallStarted {
	return runs.ToolCallStarted{
		CallID: m.callID.String(), ModelCallSequence: m.modelCallSequence,
		ToolCallIndex: m.toolCallIndex, SourceCallID: m.call.ID,
		Tool: delegateTool, ToolName: m.call.Name, Title: builtincontract.DelegateTask.Title(),
		Input: transcript.AdmittedInput(m.arguments), Effect: toolcontract.EffectSafe,
	}
}

// Scope retains the admitted child, so continuation cannot obtain this start from
// admitProcess again.
func (i *interactionSession) continuedDelegateTools() []runs.ExecutorEvent {
	i.state.mu.Lock()
	var canceled scoperun.ProcessID
	switch i.state.boundary {
	case interactionBoundaryAccepted:
	case interactionBoundarySubtreePrepared:
		canceled = i.state.subtree.control.Target
	default:
		i.state.mu.Unlock()
		return nil
	}
	children := maps.Clone(i.state.delegateChildren)
	i.state.mu.Unlock()

	retired := projectedSubtrees(children)
	if canceled.Valid() {
		retired[canceled] = struct{}{}
	}
	type reopenedTool struct {
		member runs.ExecutorMember
		start  runs.ToolCallStarted
	}
	var reopened []reopenedTool
	for _, managed := range children {
		// The surviving parent is still owed the canceled child's result.
		// Skip only calls whose owner is inside a retired subtree, including
		// calls issued by the member's internal Interaction process.
		parent := managed.identity.parentID
		if retired.contains(parent) {
			continue
		}
		managed.mu.Lock()
		finished, start := managed.parentToolFinished, managed.toolStart()
		managed.mu.Unlock()
		if !finished {
			reopened = append(reopened, reopenedTool{member: i.executorMember(parent), start: start})
		}
	}
	slices.SortFunc(reopened, func(left, right reopenedTool) int {
		if parent := strings.Compare(left.member.MemberID, right.member.MemberID); parent != 0 {
			return parent
		}
		if call := cmp.Compare(left.start.ModelCallSequence, right.start.ModelCallSequence); call != 0 {
			return call
		}
		return cmp.Compare(left.start.ToolCallIndex, right.start.ToolCallIndex)
	})
	events := make([]runs.ExecutorEvent, len(reopened))
	for index, value := range reopened {
		events[index] = runs.ExecutorEvent{Member: value.member, Payload: value.start}
	}
	return events
}

func (i *interactionSession) installDeployments(deployments *interactionDeploymentSet) error {
	if deployments == nil || !deployments.root.Valid() {
		return errors.New("execution: install invalid Interaction deployments")
	}
	i.state.mu.Lock()
	i.state.deployments = deployments
	i.deployment = deployments.root
	i.state.mu.Unlock()
	return nil
}

func (i *interactionSession) registerDelegateCalls(
	invocation modelCallSource,
	message *corechat.Message,
) error {
	if !invocation.valid() || message == nil {
		return errors.New("execution: cannot register unattributed Delegate calls")
	}
	deployments, err := i.state.boundDeployments()
	if err != nil {
		return err
	}
	for index, call := range message.ToolCalls() {
		target, managed := deployments.delegateTarget(invocation.program, call.Name)
		if !managed {
			continue
		}
		arguments, err := decodeDelegateCall(call, target.Descriptor())
		if err != nil {
			// Scope applies the same contract before it starts a child and answers
			// malformed input with an ordinary Tool error.
			continue
		}
		childKey, err := interaction.DelegateChildKey(invocation.sequence, call)
		if err != nil {
			return err
		}
		identity := delegateCallIdentity{
			parentID: invocation.effect.Process, childKey: childKey,
		}
		callID, err := logicalToolCallID(
			invocation.effect.Process, invocation.sequence, uint32(index), call.ID, call.Name,
		)
		if err != nil {
			return err
		}
		managedCall := &managedDelegateCall{
			identity: identity, target: target.Ref(),
			call: call, arguments: arguments,
			modelCallSequence: invocation.sequence, toolCallIndex: uint32(index),
			callID: callID,
		}
		i.state.mu.Lock()
		if prior := i.state.delegateCalls[identity]; prior != nil {
			i.state.mu.Unlock()
			return fmt.Errorf(
				"execution: Delegate child %q was registered more than once for parent %s",
				childKey, invocation.effect.Process,
			)
		}
		i.state.delegateCalls[identity] = managedCall
		i.state.mu.Unlock()
	}
	return nil
}

func decodeDelegateCall(call corechat.ToolCall, descriptor scoperun.Descriptor) (tool.Arguments, error) {
	erased, err := scoperun.ParsePayload([]byte(call.Arguments))
	if err != nil {
		return tool.Arguments{}, err
	}
	erased, err = descriptor.AdmitInput(erased)
	if err != nil {
		return tool.Arguments{}, err
	}
	if _, err := erased.Decode[delegateInput](); err != nil {
		return tool.Arguments{}, err
	}
	return tool.TakeArguments(erased.JSON())
}

func (i *interactionSession) executorMember(processID scoperun.ProcessID) runs.ExecutorMember {
	member, found := i.executorMemberByProcessID(processID)
	if !found {
		return runs.ExecutorMember{}
	}
	return member
}

func (i *interactionSession) memberOwner(processID scoperun.ProcessID) (scoperun.ProcessID, bool) {
	for current := processID; current.Valid(); {
		i.state.mu.Lock()
		managed := i.state.delegateChildren[current]
		i.state.mu.Unlock()
		if managed != nil || current == i.rootID {
			return current, true
		}
		parent, child := current.Parent()
		if !child {
			break
		}
		current = parent
	}
	return scoperun.ProcessID{}, false
}

// memberRun is the Run that the work of a Process belongs to.
func (i *interactionSession) memberRun(processID scoperun.ProcessID) (identity.RunID, error) {
	owner, found := i.memberOwner(processID)
	if !found {
		return identity.RunID{}, fmt.Errorf("execution: Process %s belongs to no Run", processID)
	}
	if owner == i.rootID {
		return i.start.RunID, nil
	}
	i.state.mu.Lock()
	managed := i.state.delegateChildren[owner]
	i.state.mu.Unlock()
	managed.mu.Lock()
	defer managed.mu.Unlock()
	return managed.binding.RunID, nil
}

func (i *interactionSession) executorMemberByProcessID(processID scoperun.ProcessID) (runs.ExecutorMember, bool) {
	owner, found := i.memberOwner(processID)
	if !found {
		return runs.ExecutorMember{}, false
	}
	if owner == i.rootID {
		return runs.ExecutorMember{MemberID: owner.String()}, true
	}
	i.state.mu.Lock()
	managed := i.state.delegateChildren[owner]
	i.state.mu.Unlock()
	parent, found := i.executorMemberByProcessID(managed.identity.parentID)
	if !found {
		return runs.ExecutorMember{}, false
	}
	return runs.ExecutorMember{MemberID: owner.String(), ParentID: parent.MemberID, SpawnCallID: managed.call.ID}, true
}

func (i *interactionSession) toolCallMember(processID scoperun.ProcessID) (runs.ExecutorMember, bool) {
	owner, found := i.memberOwner(processID)
	if !found || i.state.projectedDelegate(owner) {
		return runs.ExecutorMember{}, false
	}
	return i.executorMemberByProcessID(owner)
}
