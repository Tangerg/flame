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
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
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
	call               chat.ToolCall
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

func (i *interactionState) projectedDelegate(processID scoperun.ProcessID) bool {
	i.mu.Lock()
	managed := i.delegateChildren[processID]
	i.mu.Unlock()
	return managed != nil && managed.projected()
}

// The child Run owns what it changed, so the call that started it has no effect
// of its own.
func (m *managedDelegateCall) toolStart() runs.ToolCallStarted {
	return runs.ToolCallStarted{
		CallID: m.callID.String(), ModelCallSequence: m.modelCallSequence,
		ToolCallIndex: m.toolCallIndex, SourceCallID: m.call.ID,
		Tool: delegateTool, ToolName: m.call.Name, Title: builtin.DelegateTask.Title(),
		Input: transcript.AdmittedInput(m.arguments), Effect: toolcontract.EffectSafe,
	}
}

// Scope retains the admitted child, so continuation cannot obtain this start from
// admitProcess again.
func (i *interactionSession) continuedDelegateTools() ([]runs.ExecutorEvent, error) {
	i.state.mu.Lock()
	var canceled scoperun.ProcessID
	switch i.state.boundary {
	case interactionBoundaryAccepted:
	case interactionBoundarySubtreePrepared:
		canceled = i.state.subtree.control.Target
	default:
		i.state.mu.Unlock()
		return nil, nil
	}
	children := maps.Clone(i.state.delegateChildren)
	i.state.mu.Unlock()

	retired := projectedSubtrees(children)
	if canceled.Valid() {
		retired[canceled] = struct{}{}
	}
	type reopenedTool struct {
		memberID string
		start    runs.ToolCallStarted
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
			owner, found := i.memberOwner(parent)
			if !found {
				return nil, fmt.Errorf("execution: resumed delegate call has no owner for %s", parent)
			}
			reopened = append(reopened, reopenedTool{memberID: owner.String(), start: start})
		}
	}
	slices.SortFunc(reopened, func(left, right reopenedTool) int {
		if parent := strings.Compare(left.memberID, right.memberID); parent != 0 {
			return parent
		}
		if call := cmp.Compare(left.start.ModelCallSequence, right.start.ModelCallSequence); call != 0 {
			return call
		}
		return cmp.Compare(left.start.ToolCallIndex, right.start.ToolCallIndex)
	})
	events := make([]runs.ExecutorEvent, len(reopened))
	for index, value := range reopened {
		events[index] = runs.ExecutorEvent{MemberID: value.memberID, Payload: value.start}
	}
	return events, nil
}

func (i *interactionSession) installDeployments(deployments *interactionDeploymentSet) error {
	if deployments == nil || !deployments.root.Valid() {
		return errors.New("execution: install invalid interaction deployments")
	}
	i.state.mu.Lock()
	i.state.deployments = deployments
	i.deployment = deployments.root
	i.state.mu.Unlock()
	return nil
}

func (i *interactionSession) registerDelegateCalls(
	invocation modelCallSource,
	message *chat.Message,
) error {
	if !invocation.valid() || message == nil {
		return errors.New("execution: cannot register unattributed delegate calls")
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
		callIdentity := delegateCallIdentity{
			parentID: invocation.effect.Process, childKey: childKey,
		}
		callID, err := logicalToolCallID(
			invocation.effect.Process, invocation.sequence, uint32(index), call.ID, call.Name,
		)
		if err != nil {
			return err
		}
		managedCall := &managedDelegateCall{
			identity: callIdentity, target: target.Ref(),
			call: call, arguments: arguments,
			modelCallSequence: invocation.sequence, toolCallIndex: uint32(index),
			callID: callID,
		}
		i.state.mu.Lock()
		if prior := i.state.delegateCalls[callIdentity]; prior != nil {
			i.state.mu.Unlock()
			return fmt.Errorf(
				"execution: delegate child %q was registered more than once for parent %s",
				childKey, invocation.effect.Process,
			)
		}
		i.state.delegateCalls[callIdentity] = managedCall
		i.state.mu.Unlock()
	}
	return nil
}

func decodeDelegateCall(call chat.ToolCall, descriptor scoperun.Descriptor) (tool.Arguments, error) {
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
		return identity.RunID{}, fmt.Errorf("execution: process %s belongs to no run", processID)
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

func (i *interactionSession) toolCallMember(processID scoperun.ProcessID) (scoperun.ProcessID, bool) {
	owner, found := i.memberOwner(processID)
	return owner, found && !i.state.projectedDelegate(owner)
}
