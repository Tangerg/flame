package execution

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// settledCall is the result of one Tool call a model response proposed. The
// result of a stopped call reached a process that had already ended. A Delegate
// call knows how its child ended.
type settledCall struct {
	process  scoperun.ProcessID
	program  scoperun.ProgramRef
	sequence uint64
	entry    interaction.ResultEntry
	delegate *delegateCall
	child    scoperun.Termination
	stopped  bool
}

func (s settledCall) failure() *tool.Failure {
	switch {
	case s.entry.Disposition == interaction.ResultSucceeded:
		return nil
	case s.stopped:
		return &tool.Failure{Kind: tool.FailureCanceled}
	case s.child.Cause() == scoperun.TerminationCauseHostCancellation:
		return &tool.Failure{Kind: tool.FailureChildRunCanceled}
	case s.entry.Disposition == interaction.ResultRejected:
		return &tool.Failure{Kind: tool.FailureRejected}
	default:
		return &tool.Failure{Kind: tool.FailureExecution}
	}
}

func (s settledCall) identity() (runs.InvocationID, error) {
	return logicalToolCallID(s.process, s.sequence, s.entry.ToolCallIndex, s.entry.Call.ID, s.entry.Call.Name)
}

// settledCalls reads the results a change brings to members that are still
// open: a Tool answers with its own Effect, a Delegate with the end of its
// child.
func (i *interactionSession) settledCalls(ctx context.Context, change treeChange) ([]settledCall, error) {
	effects, err := change.settledEffects()
	if err != nil {
		return nil, err
	}
	// Scope also settles Effects inside canceled subtrees. Their product members
	// have closed, but the surviving caller still needs its result.
	i.state.mu.Lock()
	delegates := i.state.bindings.endedDelegates(change.after.inspection)
	i.state.mu.Unlock()
	var calls []settledCall
	for _, effect := range effects {
		process := effect.request.ID().Process
		if _, id := i.state.member(process); id.IsZero() {
			continue
		}
		// Only refusal settles a child start Effect.
		if start, found := effect.request.Effect().ChildStart(); found {
			child, err := process.Child(start.Key)
			if err != nil {
				return nil, err
			}
			i.state.mu.Lock()
			refused := i.state.bindings.calls[child]
			i.state.mu.Unlock()
			if refused != nil {
				delegates = append(delegates, refused)
			}
			continue
		}
		call, err := i.toolSettlement(effect)
		if err != nil {
			return nil, err
		}
		if call != nil {
			calls = append(calls, *call)
		}
	}
	answers, err := i.delegateAnswers(ctx, change, delegates)
	if err != nil {
		return nil, err
	}
	calls = append(calls, answers...)
	for index, call := range calls {
		caller, _ := change.before.inspection.Process(call.process)
		calls[index].program = caller.Program
		calls[index].stopped = caller.Status == scoperun.StatusDraining
	}
	return calls, nil
}

// toolSettlement reads the result a settled Tool Effect established. An Unknown
// outcome and a request for input establish none.
func (i *interactionSession) toolSettlement(effect settledEffect) (*settledCall, error) {
	invocation, found, err := i.toolInvocation(effect.request)
	if err != nil || !found {
		return nil, err
	}
	call := invocation.ToolCall()
	settlement, err := interaction.DecodeToolSettlement(call, effect.outcome)
	if err != nil || settlement.Result == nil {
		return nil, err
	}
	return &settledCall{
		process: effect.request.ID().Process, sequence: invocation.ModelCallSequence(),
		entry: interaction.ResultEntry{
			Reference: invocation.Reference(), ToolCallIndex: invocation.ToolCallIndex(), Call: call,
			Result: *settlement.Result, Disposition: interaction.ResultDisposition(settlement.Outcome),
		},
	}, nil
}

// toolInvocation reads the Tool call an Effect executes; other Effects have none.
func (i *interactionSession) toolInvocation(request scoperun.EffectRequest) (interaction.ToolInvocation, bool, error) {
	if _, owned := i.state.deployments.layers[request.ProgramRef()]; !owned {
		return interaction.ToolInvocation{}, false, nil
	}
	intent, err := interaction.DecodeDispatchIntent(request.Effect())
	if _, isTool := intent.(interaction.ToolCallIntent); err != nil || !isTool {
		return interaction.ToolInvocation{}, false, err
	}
	invocation, err := interaction.ToolInvocationFromRequest(request)
	return invocation, err == nil, err
}

// delegateAnswers reads what the parents of ended children receive. Scope
// renders it only from the complete history.
func (i *interactionSession) delegateAnswers(ctx context.Context, change treeChange, delegates []*delegateCall) ([]settledCall, error) {
	if len(delegates) == 0 {
		return nil, nil
	}
	history, err := change.history(ctx, i.executionTrees)
	if err != nil {
		return nil, err
	}
	projected, err := interaction.ProjectHistory(history, i.state.deployments.interactionRefs()...)
	if err != nil {
		return nil, err
	}
	exits := make(map[scoperun.ProcessID]scoperun.Termination)
	for _, entry := range history.Entries {
		if exit, ended := entry.Record.(scoperun.Exited); ended {
			exits[exit.Process] = exit.Termination
		}
	}
	rounds := projected.SettledResults()
	answers := make([]settledCall, len(delegates))
	for index, call := range delegates {
		answer, found := call.answerIn(rounds)
		if !found {
			return nil, fmt.Errorf("execution: ended delegate call %s has no result", call.start.CallID)
		}
		answer.child = exits[call.child]
		answers[index] = answer
	}
	return answers, nil
}

func (m *delegateCall) answerIn(rounds []interaction.RoundResults) (settledCall, bool) {
	parent, _ := m.child.Parent()
	for _, round := range rounds {
		if round.ProcessID() != parent || round.ModelCallSequence() != m.start.ModelCallSequence {
			continue
		}
		for _, entry := range round.Entries() {
			if entry.ToolCallIndex == m.start.ToolCallIndex {
				return settledCall{process: parent, sequence: m.start.ModelCallSequence, entry: entry, delegate: m}, true
			}
		}
	}
	return settledCall{}, false
}
