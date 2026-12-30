package execution

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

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

// members holds live Runs, calls holds outstanding answers. A child may be
// refused without a Run or finish while its parent is still parked.
type runBindings struct {
	members map[scoperun.ProcessID]identity.RunID
	calls   map[scoperun.ProcessID]*delegateCall
}

func newRunBindings(root scoperun.ProcessID, id identity.RunID) runBindings {
	return runBindings{
		members: map[scoperun.ProcessID]identity.RunID{root: id},
		calls:   make(map[scoperun.ProcessID]*delegateCall),
	}
}

type delegateCall struct {
	child  scoperun.ProcessID
	start  runs.ToolCallStarted
	launch *childLaunch
}

// Spawned consumes the admission. Only the parent's call survives it.
type childLaunch struct {
	program scoperun.ProgramRef
	binding runs.MemberBinding
}

func (s *interactionState) member(process scoperun.ProcessID) (scoperun.ProcessID, identity.RunID) {
	id := interactionMember(process)
	s.mu.Lock()
	defer s.mu.Unlock()
	return id, s.bindings.members[id]
}

func (b runBindings) retireSubtree(target scoperun.ProcessID) {
	maps.DeleteFunc(b.members, func(member scoperun.ProcessID, _ identity.RunID) bool {
		return target.Contains(member)
	})
	// Only the caller outside the subtree still needs an answer.
	maps.DeleteFunc(b.calls, func(child scoperun.ProcessID, _ *delegateCall) bool {
		return child != target && target.Contains(child)
	})
}

func (b runBindings) forgetCalls(parent scoperun.ProcessID) {
	maps.DeleteFunc(b.calls, func(child scoperun.ProcessID, _ *delegateCall) bool {
		owner, _ := child.Parent()
		return owner == parent
	})
}

// The child Run owns what it changed, so the call that started it has no effect
// of its own.
func newDelegateCall(child scoperun.ProcessID, sequence uint64, index uint32, call chat.ToolCall, arguments tool.Arguments) (*delegateCall, error) {
	parent, _ := child.Parent()
	id, err := logicalToolCallID(parent, sequence, index, call.ID, call.Name)
	if err != nil {
		return nil, err
	}
	return &delegateCall{
		child: child,
		start: runs.ToolCallStarted{
			CallID: id.String(), ModelCallSequence: sequence,
			ToolCallIndex: index, SourceCallID: call.ID,
			Tool: delegateTool, ToolName: call.Name, Title: builtin.DelegateTask.Title(),
			Input: transcript.AdmittedInput(arguments), Effect: toolcontract.EffectSafe,
		},
	}, nil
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
		child, err := invocation.effect.Process.Child(childKey)
		if err != nil {
			return err
		}
		pending, err := newDelegateCall(child, invocation.sequence, uint32(index), call, arguments)
		if err != nil {
			return err
		}
		pending.launch = &childLaunch{program: target.Ref()}
		i.state.mu.Lock()
		i.state.bindings.calls[child] = pending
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

// Scope retains the admitted child, so continuation cannot obtain this start from
// admitProcess again.
func (i *interactionSession) continuedDelegateTools() ([]runs.ExecutorEvent, error) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	var canceled scoperun.ProcessID
	switch i.state.boundary {
	case interactionBoundaryAccepted:
	case interactionBoundarySubtreePrepared:
		canceled = i.state.subtree.control.Target
	default:
		return nil, nil
	}
	type reopenedTool struct {
		memberID string
		start    runs.ToolCallStarted
	}
	var reopened []reopenedTool
	for child, call := range i.state.bindings.calls {
		if call.launch != nil {
			continue
		}
		parent, _ := child.Parent()
		if canceled.Contains(parent) {
			continue
		}
		owner := interactionMember(parent)
		if i.state.bindings.members[owner].IsZero() {
			return nil, fmt.Errorf("execution: resumed delegate call has no owner for %s", parent)
		}
		reopened = append(reopened, reopenedTool{memberID: owner.String(), start: call.start})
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
