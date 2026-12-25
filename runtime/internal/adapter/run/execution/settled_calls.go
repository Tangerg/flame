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
	sequence uint64
	entry    interaction.ResultEntry
	delegate *managedDelegateCall
	child    scoperun.Termination
	stopped  bool
}

func (s settledCall) failure() *tool.Failure {
	detail, _ := s.entry.Result.Output.Text()
	switch {
	case s.entry.Disposition == interaction.ResultSucceeded:
		return nil
	case s.stopped:
		return &tool.Failure{Kind: tool.FailureCanceled, Detail: detail}
	case s.child.Cause() == scoperun.TerminationCauseHostCancellation:
		return &tool.Failure{Kind: tool.FailureChildRunCanceled, Detail: stopReason(s.child)}
	case s.entry.Disposition == interaction.ResultRejected:
		return &tool.Failure{Kind: tool.FailureRejected, Detail: detail}
	default:
		return &tool.Failure{Kind: tool.FailureExecution, Detail: detail}
	}
}

func (s settledCall) identity() (runs.InvocationID, error) {
	return logicalToolCallID(s.process, s.sequence, s.entry.ToolCallIndex, s.entry.Call.ID, s.entry.Call.Name)
}

// settledCalls reads the results a change brings to members that are still
// open: a Tool answers with its own Effect, a Delegate with the end of its
// child.
func (i *interactionSession) settledCalls(ctx context.Context, change treeChange) ([]settledCall, []runs.ChildRunPublication, error) {
	effects, err := change.settledEffects()
	if err != nil {
		return nil, nil, err
	}
	// Scope also settles Effects inside canceled subtrees. Their product members
	// have closed, but the surviving caller still needs its result.
	retired := i.retiredSubtrees()
	var calls []settledCall
	var aborted []runs.ChildRunPublication
	delegates := i.endedDelegates(change.after.inspection, retired)
	for _, effect := range effects {
		if retired.contains(effect.request.ID().Process) {
			continue
		}
		if refused := i.refusedDelegate(effect.request); refused != nil {
			delegates = append(delegates, refused)
			if publication, admitted := refused.abortedStart(); admitted {
				aborted = append(aborted, publication)
			}
			continue
		}
		call, err := i.toolSettlement(effect)
		if err != nil {
			return nil, nil, err
		}
		if call != nil {
			calls = append(calls, *call)
		}
	}
	answers, err := i.delegateAnswers(ctx, change, delegates)
	if err != nil {
		return nil, nil, err
	}
	calls = append(calls, answers...)
	for index, call := range calls {
		caller, _ := change.before.inspection.Process(call.process)
		calls[index].stopped = caller.Status == scoperun.StatusDraining
	}
	return calls, aborted, nil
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
	if _, owned := i.state.deployments.interactions[request.ProgramRef()]; !owned {
		return interaction.ToolInvocation{}, false, nil
	}
	intent, err := interaction.DecodeDispatchIntent(request.Effect())
	if _, tool := intent.(interaction.ToolCallIntent); err != nil || !tool {
		return interaction.ToolInvocation{}, false, err
	}
	invocation, err := interaction.ToolInvocationFromRequest(request)
	return invocation, err == nil, err
}

// delegateAnswers reads what the parents of ended children receive. Scope
// renders it only from the complete history.
func (i *interactionSession) delegateAnswers(ctx context.Context, change treeChange, delegates []*managedDelegateCall) ([]settledCall, error) {
	if len(delegates) == 0 {
		return nil, nil
	}
	history, err := readExecutionHistory(ctx, i.executionTrees, change.before.head, change.before.segment.Root)
	if err != nil {
		return nil, err
	}
	history.Entries = append(history.Entries, change.entries...)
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
	for index, managed := range delegates {
		answer, found := managed.answerIn(rounds)
		if !found {
			return nil, fmt.Errorf("execution: ended Delegate call %s has no result", managed.callID)
		}
		managed.mu.Lock()
		answer.child = exits[managed.childProcessID]
		managed.mu.Unlock()
		answers[index] = answer
	}
	return answers, nil
}

func (m *managedDelegateCall) answerIn(rounds []interaction.RoundResults) (settledCall, bool) {
	for _, round := range rounds {
		if round.ProcessID() != m.identity.parentID || round.ModelCallSequence() != m.modelCallSequence {
			continue
		}
		for _, entry := range round.Entries() {
			if entry.ToolCallIndex == m.toolCallIndex {
				return settledCall{process: m.identity.parentID, sequence: m.modelCallSequence, entry: entry, delegate: m}, true
			}
		}
	}
	return settledCall{}, false
}
