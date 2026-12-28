package runs

import (
	"fmt"
	"maps"
	"time"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

func (p waitingCancellationPlan) cancellation(
	prepared PreparedWaitingSubtreeCancellation,
	reason string,
	finishedAt time.Time,
) (waitingSubtreeCancellationState, error) {
	if err := p.matchSubtree(prepared); err != nil {
		return waitingSubtreeCancellationState{}, err
	}
	state := waitingSubtreeCancellationState{
		partition:     p.waitingCancellationTree,
		Checkpoint:    prepared.Checkpoint,
		TerminalRuns:  make([]rundomain.Replacement, 0, len(p.targetSubtree)),
		TerminalItems: make([]transcript.Replacement, 0, len(p.withdrawn)+len(p.canceledTools)),
	}
	for _, member := range p.targetSubtree {
		change, err := member.Replace().Terminate(rundomain.Termination{
			Ending: rundomain.Canceled{Detail: reason}, FinishedAt: finishedAt,
		})
		if err != nil {
			return waitingSubtreeCancellationState{}, fmt.Errorf("runs: cancel waiting Run %q: %w", member.ID(), err)
		}
		state.TerminalRuns = append(state.TerminalRuns, change)
	}
	for _, item := range p.withdrawn {
		change, err := item.Withdraw(transcript.ResolutionOwnerCancel, finishedAt)
		if err != nil {
			return waitingSubtreeCancellationState{}, fmt.Errorf("runs: withdraw subtree request %q: %w", item.ID(), err)
		}
		state.TerminalItems = append(state.TerminalItems, change)
	}
	for _, item := range p.canceledTools {
		change, err := item.AbandonToolCall(tool.Failure{Kind: tool.FailureCanceled}, finishedAt)
		if err != nil {
			return waitingSubtreeCancellationState{}, fmt.Errorf("runs: settle waiting Item %q: %w", item.ID(), err)
		}
		state.TerminalItems = append(state.TerminalItems, change)
	}
	return state, nil
}

// The session claim fixes the product tree. The executor must have captured
// the same members and surviving requests before either side can advance.
func (p waitingCancellationPlan) matchSubtree(prepared PreparedWaitingSubtreeCancellation) error {
	if !maps.Equal(prepared.CanceledMembers, p.canceledMembers) {
		return fmt.Errorf("runs: executor's canceled members differ from the subtree of Run %q", p.target.ID())
	}
	expected := make(map[inputRequestKey]OpenInterrupt, len(p.survivingInterrupts))
	for _, request := range p.survivingInterrupts {
		expected[inputRequestIdentity(request.MemberID, request.RequestID)] = request
	}
	for _, boundary := range prepared.PendingInterruptions {
		key := inputRequestIdentity(boundary.MemberID, boundary.RequestID)
		request, found := expected[key]
		if !found || boundary.Interrupt == nil || request.Type() != boundary.Interrupt.Type() {
			return fmt.Errorf("runs: executor changed surviving interruption %q/%q", boundary.MemberID, boundary.RequestID)
		}
		delete(expected, key)
	}
	if len(expected) != 0 {
		return fmt.Errorf("runs: executor omitted %d surviving input requests", len(expected))
	}
	return nil
}

func (p waitingCancellationPlan) treeContinuation() (*treeContinuation, error) {
	continuation := &treeContinuation{
		rootRunID:     p.root.ID(),
		continuations: p.survivingContinuations,
		runs:          p.survivingRuns,
		items:         p.items,
	}
	if err := continuation.validate(); err != nil {
		return nil, fmt.Errorf("runs: waiting cancellation continuation: %w", err)
	}
	return continuation, nil
}
