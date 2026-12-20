package runs

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/samber/lo"
)

func NewPreparedWaitingSubtreeCancellation(
	canceledMemberIDs []string,
	pendingInterruptions []MemberInterruption,
	checkpoint ExecutorCheckpoint,
	change waitingSubtreeChange,
) (PreparedWaitingSubtreeCancellation, error) {
	prepared := PreparedWaitingSubtreeCancellation{
		canceledMemberIDs:    slices.Clone(canceledMemberIDs),
		pendingInterruptions: cloneMemberInterruptions(pendingInterruptions),
		checkpoint:           checkpoint.Clone(),
		change:               change,
	}
	if err := prepared.validate(); err != nil {
		return PreparedWaitingSubtreeCancellation{}, err
	}
	return prepared, nil
}

func (p PreparedWaitingSubtreeCancellation) CanceledMemberIDs() []string {
	return slices.Clone(p.canceledMemberIDs)
}

func (p PreparedWaitingSubtreeCancellation) PendingInterruptions() []MemberInterruption {
	return cloneMemberInterruptions(p.pendingInterruptions)
}

func (p PreparedWaitingSubtreeCancellation) Checkpoint() ExecutorCheckpoint {
	return p.checkpoint.Clone()
}

func (p PreparedWaitingSubtreeCancellation) Apply(disposition WaitingSubtreeDisposition) error {
	if p.change == nil {
		return errors.New("runs: apply malformed prepared waiting subtree cancellation")
	}
	return p.change.Apply(disposition)
}

func (p PreparedWaitingSubtreeCancellation) Continue(ctx context.Context) error {
	if p.change == nil {
		return errors.New("runs: continue malformed prepared waiting subtree cancellation")
	}
	return p.change.Continue(ctx)
}

func (p PreparedWaitingSubtreeCancellation) Discard() error {
	if p.change == nil {
		return errors.New("runs: discard malformed prepared waiting subtree cancellation")
	}
	return p.change.Discard()
}

func (p PreparedWaitingSubtreeCancellation) validate() error {
	if lo.IsNil(p.change) {
		return errors.New("runs: prepared waiting subtree cancellation has no executor change")
	}
	if err := p.checkpoint.Validate(); err != nil {
		return err
	}
	if len(p.canceledMemberIDs) == 0 {
		return errors.New("runs: prepared waiting subtree cancellation has no canceled members")
	}
	canceledMembers := make(map[string]struct{}, len(p.canceledMemberIDs))
	for _, memberID := range p.canceledMemberIDs {
		if err := ValidateMember(memberID); err != nil {
			return fmt.Errorf("runs: prepared waiting subtree cancellation: %w", err)
		}
		if _, duplicate := canceledMembers[memberID]; duplicate {
			return fmt.Errorf("runs: prepared waiting subtree cancellation repeats member %q", memberID)
		}
		canceledMembers[memberID] = struct{}{}
	}
	requests := make(map[inputRequestKey]struct{}, len(p.pendingInterruptions))
	for index, interruption := range p.pendingInterruptions {
		if err := ValidateMember(interruption.MemberID); err != nil {
			return fmt.Errorf("runs: prepared waiting subtree interruption[%d]: %w", index, err)
		}
		if err := validateRequest(interruption.RequestID); err != nil {
			return fmt.Errorf("runs: prepared waiting subtree interruption[%d]: %w", index, err)
		}
		if _, canceled := canceledMembers[interruption.MemberID]; canceled {
			return fmt.Errorf(
				"runs: prepared waiting subtree interruption[%d] belongs to canceled member %q",
				index,
				interruption.MemberID,
			)
		}
		if err := validateInterrupt(interruption.Interrupt); err != nil {
			return fmt.Errorf("runs: prepared waiting subtree interruption[%d]: %w", index, err)
		}
		identity := inputRequestIdentity(interruption.MemberID, interruption.RequestID)
		if _, duplicate := requests[identity]; duplicate {
			return fmt.Errorf(
				"runs: prepared waiting subtree cancellation repeats interruption %q/%q",
				identity.memberID,
				identity.requestID,
			)
		}
		requests[identity] = struct{}{}
	}
	return nil
}

type waitingCancellationTransformation struct {
	terminalRuns  []rundomain.Replacement
	terminalItems []transcript.Replacement
	continuation  *treeContinuation
	checkpoint    ExecutorCheckpoint
}

type waitingCancellationBuilder struct {
	plan       waitingCancellationPlan
	reason     string
	finishedAt time.Time
	prepared   PreparedWaitingSubtreeCancellation
}

func prepareWaitingCancellationTransformation(
	plan waitingCancellationPlan,
	reason string,
	finishedAt time.Time,
	prepared PreparedWaitingSubtreeCancellation,
) (waitingCancellationTransformation, error) {
	builder := waitingCancellationBuilder{
		plan: plan, reason: reason, finishedAt: finishedAt, prepared: prepared,
	}
	return builder.build()
}

func (w waitingCancellationBuilder) build() (waitingCancellationTransformation, error) {
	if err := w.validate(); err != nil {
		return waitingCancellationTransformation{}, err
	}
	terminalRuns, err := w.terminalProjection()
	if err != nil {
		return waitingCancellationTransformation{}, err
	}
	terminalItems, err := w.settleWaitingItems()
	if err != nil {
		return waitingCancellationTransformation{}, err
	}
	result := waitingCancellationTransformation{
		terminalRuns: terminalRuns, terminalItems: terminalItems, checkpoint: w.prepared.checkpoint,
	}
	if !w.plan.staysWaiting() {
		result.continuation, err = w.treeContinuation()
	}
	return result, err
}

func (w waitingCancellationBuilder) validate() error {
	if w.finishedAt.IsZero() {
		return errors.New("runs: waiting cancellation finish time is required")
	}
	if err := w.prepared.checkpoint.ValidateOwnership(
		w.plan.pending.Root().MemberID,
		w.plan.root.SessionID(),
	); err != nil {
		return fmt.Errorf("runs: invalid prepared waiting subtree checkpoint ownership: %w", err)
	}
	if len(w.prepared.canceledMemberIDs) != len(w.plan.canceledMembers) {
		return fmt.Errorf("runs: executor canceled %d members, target subtree has %d", len(w.prepared.canceledMemberIDs), len(w.plan.canceledMembers))
	}
	for _, id := range w.prepared.canceledMemberIDs {
		if _, expected := w.plan.canceledMembers[id]; !expected {
			return fmt.Errorf("runs: executor canceled unexpected member %q", id)
		}
	}
	expected := make(map[inputRequestKey]OpenInterrupt, len(w.plan.survivingInterrupts))
	for _, request := range w.plan.survivingInterrupts {
		expected[inputRequestIdentity(request.MemberID, request.RequestID)] = request
	}
	for _, boundary := range w.prepared.pendingInterruptions {
		key := inputRequestIdentity(boundary.MemberID, boundary.RequestID)
		request, found := expected[key]
		if !found || request.Type() != boundary.Interrupt.Type() {
			return fmt.Errorf("runs: executor changed surviving interruption %q/%q", boundary.MemberID, boundary.RequestID)
		}
		delete(expected, key)
	}
	if len(expected) != 0 {
		return fmt.Errorf("runs: executor omitted %d surviving input requests", len(expected))
	}
	return nil
}

func (w waitingCancellationBuilder) terminalProjection() ([]rundomain.Replacement, error) {
	var terminalRuns []rundomain.Replacement
	for _, member := range w.plan.targetSubtree {
		replacement, err := member.Replace().Terminate(rundomain.Termination{
			Ending: rundomain.Canceled{Detail: w.reason}, FinishedAt: w.finishedAt,
		})
		if err != nil {
			return nil, fmt.Errorf("runs: cancel waiting Run %q: %w", member.ID(), err)
		}
		terminalRuns = append(terminalRuns, replacement)
	}
	return terminalRuns, nil
}

func (w waitingCancellationBuilder) settleWaitingItems() ([]transcript.Replacement, error) {
	terminalItems := make([]transcript.Replacement, 0, len(w.plan.withdrawn)+len(w.plan.canceledTools))
	for _, item := range w.plan.withdrawn {
		change, err := item.Withdraw(transcript.ResolutionOwnerCancel, w.finishedAt, &tool.Failure{Kind: tool.FailureExecution, Detail: w.reason})
		if err != nil {
			return nil, fmt.Errorf("runs: withdraw subtree request %q: %w", item.ID(), err)
		}
		terminalItems = append(terminalItems, change)
	}
	for _, item := range w.plan.canceledTools {
		itemFailure := tool.Failure{
			Kind:   tool.FailureExecution,
			Detail: w.reason,
		}
		itemReplacement, err := item.AbandonToolCall(&itemFailure, w.finishedAt)
		if err != nil {
			return nil, fmt.Errorf("runs: settle waiting Item %q: %w", item.ID(), err)
		}
		terminalItems = append(terminalItems, itemReplacement)
	}
	return terminalItems, nil
}

func (w waitingCancellationBuilder) treeContinuation() (*treeContinuation, error) {
	continuation := &treeContinuation{
		rootRunID:     w.plan.pending.Root().RunID,
		continuations: slices.Clone(w.plan.survivingContinuations),
		runs:          maps.Clone(w.plan.survivingRuns),
		items:         maps.Clone(w.plan.items),
	}
	if err := continuation.validate(); err != nil {
		return nil, fmt.Errorf(
			"runs: waiting cancellation continuation: %w",
			err,
		)
	}
	return continuation, nil
}

type inputRequestKey struct {
	memberID  string
	requestID string
}

func inputRequestIdentity(memberID, requestID string) inputRequestKey {
	return inputRequestKey{memberID: memberID, requestID: requestID}
}

func (w waitingCancellationTransformation) commitState(tree waitingCancellationTree, id CommitID) waitingSubtreeCancellationState {
	return waitingSubtreeCancellationState{
		partition: tree, CommitID: id, Checkpoint: w.checkpoint,
		TerminalRuns: w.terminalRuns, TerminalItems: w.terminalItems,
	}
}
