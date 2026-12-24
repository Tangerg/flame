package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *InteractionExecutor) PrepareWaitingSubtreeCancellation(
	ctx context.Context,
	request runs.WaitingSubtreeCancellationRequest,
) (runs.PreparedWaitingSubtreeCancellation, error) {
	continuation := request.Continuation()
	ref := runs.ExecutorRef{
		SessionID:  continuation.Session.ID(),
		ExecutorID: continuation.ExecutorID,
	}
	session, err := i.session(ref)
	if errors.Is(err, runs.ErrExecutorNotLive) {
		session, err = i.restoreContinuationTree(ctx, ref, continuation, interactionBoundaryWaiting, nil)
	}
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	control, err := waitingControl(request)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	return session.prepareWaitingSubtreeCancellation(ctx, continuation.Checkpoint, control)
}

func (i *interactionSession) prepareWaitingSubtreeCancellation(
	ctx context.Context,
	expectedCheckpoint runs.ExecutorCheckpoint,
	control scoperun.Cancellation,
) (_ runs.PreparedWaitingSubtreeCancellation, err error) {
	if ctx == nil {
		return runs.PreparedWaitingSubtreeCancellation{}, errors.New(
			"execution: waiting subtree preparation context is required",
		)
	}
	if _, bounded := ctx.Deadline(); !bounded {
		return runs.PreparedWaitingSubtreeCancellation{}, errors.New(
			"execution: waiting subtree preparation requires a deadline",
		)
	}
	targetID := control.Target
	preparedSignal, err := i.claimSubtreePreparation(expectedCheckpoint, targetID)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	defer func() {
		if err == nil {
			return
		}
		i.failSubtreePreparation(preparedSignal)
		discardCtx, cancelDiscard := context.WithTimeout(context.WithoutCancel(ctx), executionCleanupTimeout)
		_ = i.discardPreparedSubtree(discardCtx)
		cancelDiscard()
	}()

	// A requested cancellation commits the moment it is submitted, so preparation
	// decides against the parked cut and leaves submission to Apply.
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, fmt.Errorf("execution: capture waiting Interaction subtree: %w", err)
	}
	if target, held := inspection.Process(targetID); !held || target.Status.Terminal() {
		return runs.PreparedWaitingSubtreeCancellation{}, errors.New("execution: waiting subtree target is unavailable")
	}
	canceled := i.canceledSubtree(inspection, targetID)
	checkpoint, err := i.executorCheckpoint(inspection)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	canceledMembers, err := i.executorMemberIDs(canceled)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	interruptions, err := i.memberInterruptions(inspection)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	interruptions = slices.DeleteFunc(interruptions, func(interruption runs.MemberInterruption) bool {
		return slices.Contains(canceledMembers, interruption.MemberID)
	})
	change := &interactionWaitingSubtreeChange{
		session: i, checkpoint: checkpoint.Clone(),
		control:  control,
		canceled: slices.Clone(canceled),
	}
	prepared, err := runs.NewPreparedWaitingSubtreeCancellation(canceledMembers, interruptions, checkpoint, change)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, fmt.Errorf("execution: build prepared waiting subtree cancellation: %w", err)
	}
	if err := i.completeSubtreePreparation(preparedSignal, change); err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	change.armExpiration(ctx)
	return prepared, nil
}

func (i *interactionSession) claimSubtreePreparation(
	expectedCheckpoint runs.ExecutorCheckpoint,
	targetID scoperun.ProcessID,
) (chan struct{}, error) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	switch {
	case i.state.phase == interactionFinished || i.state.process == nil:
		return nil, runs.ErrExecutorNotLive
	case i.state.boundary != interactionBoundaryWaiting:
		return nil, fmt.Errorf("%w: Interaction tree is crossing another execution boundary", runs.ErrExecutionClaimed)
	case i.state.observer != nil:
		return nil, fmt.Errorf("%w: Interaction tree has an active observer", runs.ErrExecutionClaimed)
	case !i.state.waitingCheckpoint.Equal(expectedCheckpoint):
		return nil, fmt.Errorf(
			"%w: live Interaction checkpoint differs from the waiting subtree request",
			runs.ErrInvalidExecutorCheckpoint,
		)
	case i.state.delegateChildren[targetID] == nil:
		return nil, errors.New("execution: waiting subtree target has no delegate binding")
	}
	preparedSignal := make(chan struct{})
	i.state.boundary = interactionBoundarySubtreePreparing
	i.state.subtreePrepared = preparedSignal
	return preparedSignal, nil
}

func (i *interactionSession) executorMemberIDs(
	processIDs []scoperun.ProcessID,
) ([]string, error) {
	members := make([]string, len(processIDs))
	for index, processID := range processIDs {
		member, found := i.executorMemberByProcessID(processID)
		if !found || member.MemberID != processID.String() {
			return nil, fmt.Errorf(
				"execution: Interaction Process %s has no exact product member",
				processID,
			)
		}
		members[index] = member.MemberID
	}
	return members, nil
}

func (i *interactionSession) failSubtreePreparation(preparedSignal chan struct{}) {
	i.state.mu.Lock()
	if i.state.boundary == interactionBoundarySubtreePreparing &&
		i.state.subtreePrepared == preparedSignal {
		i.state.boundary = interactionBoundaryWaiting
		i.state.subtreePrepared = nil
		close(preparedSignal)
	}
	i.state.mu.Unlock()
}

func (i *interactionSession) completeSubtreePreparation(
	preparedSignal chan struct{},
	change *interactionWaitingSubtreeChange,
) error {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	if i.state.phase == interactionFinished || i.state.boundary != interactionBoundarySubtreePreparing ||
		i.state.subtreePrepared != preparedSignal || i.state.subtreeChange != nil {
		if i.state.subtreePrepared == preparedSignal {
			i.state.subtreePrepared = nil
			close(preparedSignal)
		}
		return runs.ErrExecutorNotLive
	}
	i.state.boundary = interactionBoundarySubtreePrepared
	i.state.subtreeChange = change
	i.state.subtreePrepared = nil
	close(preparedSignal)
	return nil
}

func (i *interactionSession) canceledSubtree(
	inspection scoperun.TreeInspection,
	targetID scoperun.ProcessID,
) []scoperun.ProcessID {
	i.state.mu.Lock()
	deployments := i.state.deployments
	i.state.mu.Unlock()
	canceled := make([]scoperun.ProcessID, 0)
	for _, snapshot := range inspection.Processes {
		if snapshot.Status.Terminal() ||
			(deployments != nil && deployments.interactionChild(snapshot.Program)) {
			continue
		}
		processID := snapshot.ID
		if targetID.Contains(processID) {
			canceled = append(canceled, processID)
		}
	}
	slices.SortFunc(canceled, func(left, right scoperun.ProcessID) int {
		return strings.Compare(left.String(), right.String())
	})
	return canceled
}
