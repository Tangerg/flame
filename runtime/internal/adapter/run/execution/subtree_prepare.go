package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *InteractionExecutor) PrepareWaitingSubtreeCancellation(
	ctx context.Context,
	request runs.WaitingSubtreeCancellationRequest,
) (runs.PreparedWaitingSubtreeCancellation, error) {
	control, err := waitingStop(request)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	continuation := request.Continuation()
	ref := request.ExecutorRef()
	session, err := i.session(ref)
	if errors.Is(err, runs.ErrExecutorNotLive) {
		session, err = i.restoreContinuationTree(ctx, ref, continuation, interactionBoundaryWaiting, nil)
	}
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	claim, err := session.claimSubtree(continuation.Checkpoint, control)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	prepared, err := claim.prepare(ctx)
	if err != nil {
		claim.Discard()
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	return prepared, nil
}

func (i *interactionSession) claimSubtree(checkpoint runs.ExecutorCheckpoint, control scoperun.Cancellation) (*subtreeClaim, error) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	switch {
	case i.state.phase == interactionFinished || i.state.process == nil || i.lifetime.releasing.Err() != nil:
		return nil, runs.ErrExecutorNotLive
	case i.state.boundary != interactionBoundaryWaiting || i.state.observer != nil:
		return nil, runs.ErrExecutionClaimed
	case !i.state.waitingCheckpoint.Equal(checkpoint):
		return nil, fmt.Errorf("%w: live Interaction checkpoint differs from the waiting subtree request", runs.ErrInvalidExecutorCheckpoint)
	case i.state.delegateChildren[control.Target] == nil:
		return nil, errors.New("execution: waiting subtree target has no delegate binding")
	}
	claim := &subtreeClaim{session: i, control: control, done: make(chan struct{})}
	i.state.boundary = interactionBoundarySubtreePreparing
	i.state.subtree = claim
	return claim, nil
}

func (c *subtreeClaim) prepare(ctx context.Context) (runs.PreparedWaitingSubtreeCancellation, error) {
	session := c.session
	inspection, err := session.inspectCommittedTree(ctx)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, fmt.Errorf("execution: capture waiting Interaction subtree: %w", err)
	}
	if target, held := inspection.Process(c.control.Target); !held || target.Status.Terminal() {
		return runs.PreparedWaitingSubtreeCancellation{}, errors.New("execution: waiting subtree target is unavailable")
	}
	canceled, err := session.subtreeMembers(inspection, c.control.Target)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	interruptions, err := session.memberInterruptions(inspection)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}
	interruptions = slices.DeleteFunc(interruptions, func(request runs.MemberInterruption) bool {
		_, removed := canceled[request.MemberID]
		return removed
	})
	checkpoint, err := session.executorCheckpoint(inspection)
	if err != nil {
		return runs.PreparedWaitingSubtreeCancellation{}, err
	}

	session.state.mu.Lock()
	if session.state.phase == interactionFinished || session.lifetime.releasing.Err() != nil {
		session.state.mu.Unlock()
		return runs.PreparedWaitingSubtreeCancellation{}, runs.ErrExecutorNotLive
	}
	c.checkpoint = checkpoint
	session.state.boundary = interactionBoundarySubtreePrepared
	session.state.mu.Unlock()
	return runs.PreparedWaitingSubtreeCancellation{
		CanceledMembers: canceled, PendingInterruptions: interruptions,
		Checkpoint: checkpoint.Clone(), Change: c,
	}, nil
}

func (i *interactionSession) subtreeMembers(inspection scoperun.TreeInspection, target scoperun.ProcessID) (map[string]identity.RunID, error) {
	deployments, err := i.state.boundDeployments()
	if err != nil {
		return nil, err
	}
	members := make(map[string]identity.RunID)
	for _, process := range inspection.Processes {
		if process.Status.Terminal() || !target.Contains(process.ID) || deployments.interactionChild(process.Program) {
			continue
		}
		i.state.mu.Lock()
		managed := i.state.delegateChildren[process.ID]
		i.state.mu.Unlock()
		if managed == nil {
			return nil, fmt.Errorf("execution: canceled Interaction member %s has no Delegate binding", process.ID)
		}
		managed.mu.Lock()
		members[process.ID.String()] = managed.binding.RunID
		managed.mu.Unlock()
	}
	return members, nil
}
