package runs

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

// All active members park in one transaction, in the same postorder as
// their continuations. The root owns the receipt for the whole tree.
type TreeBarrierCommit struct {
	Pending    Pending
	Checkpoint ExecutorCheckpoint
	Events     []EventCommit
}

func (t TreeBarrierCommit) Root() EventCommit {
	return t.Events[len(t.Events)-1]
}

func (t treePublisher) publishTreeBarrier(
	ctx context.Context,
	routes *executorRoutes,
	barrier TreeInterrupted,
	boundaryAt time.Time,
) error {
	routes.mu.Lock()
	defer routes.mu.Unlock()
	if t.owner.canceling() {
		return nil
	}
	commit, err := t.reduceTreeBarrier(routes, barrier, boundaryAt)
	if err != nil {
		return err
	}
	t.rootSpec.admission.BeginSettlement()
	if err := t.publications.barriers.CommitTreeBarrier(ctx, commit); err != nil {
		return fmt.Errorf("runs: commit tree interrupt barrier: %w", err)
	}
	for _, parked := range commit.Events {
		routes.byRunID[parked.RunID].settle(parked.Run)
		t.publications.previews.discard(t.rootSpec.SessionID, parked.RunID)
		t.publications.publishWaitingMoved(t.rootSpec.SessionID, parked.RunID)
	}
	return nil
}

func (t treePublisher) reduceTreeBarrier(
	routes *executorRoutes,
	barrier TreeInterrupted,
	boundaryAt time.Time,
) (TreeBarrierCommit, error) {
	if err := barrier.checkpoint.ValidateOwnership(routes.root.memberID, t.rootSpec.SessionID); err != nil {
		return TreeBarrierCommit{}, fmt.Errorf("executor tree interrupt checkpoint ownership: %w", err)
	}
	interruptionsByMemberID, err := activeInterruptionsByMemberID(routes, barrier.interruptions)
	if err != nil {
		return TreeBarrierCommit{}, err
	}
	activeRoutes, err := routes.unfinishedInPostorder()
	if err != nil {
		return TreeBarrierCommit{}, err
	}

	commit := TreeBarrierCommit{
		Checkpoint: barrier.checkpoint,
		Pending: Pending{
			ExecutorID: t.rootSpec.ExecutorID, CreatedAt: boundaryAt,
			Continuations: make([]Continuation, 0, len(activeRoutes)),
		},
		Events: make([]EventCommit, 0, len(activeRoutes)),
	}
	waiting := make([]run.Run, 0, len(activeRoutes))
	for _, route := range activeRoutes {
		next := route.reducer.clone()
		memberID := route.memberID
		parked, err := next.park(interruptionsByMemberID[memberID], route.activeDuration(boundaryAt))
		if err != nil {
			return TreeBarrierCommit{}, fmt.Errorf("park run %q: %w", route.runID, err)
		}
		if err := parked.validateRoute(route, t.rootSpec.SessionID); err != nil {
			return TreeBarrierCommit{}, err
		}
		if route == routes.root {
			parked.commit.CommitID = newRunCommitID()
		}
		if err := parked.commit.Validate(); err != nil {
			return TreeBarrierCommit{}, fmt.Errorf("park run %q: %w", route.runID, err)
		}
		waiting = append(waiting, *parked.commit.Run)
		commit.Pending.Interrupts = append(commit.Pending.Interrupts, parked.interrupts...)
		commit.Pending.Continuations = append(commit.Pending.Continuations, Continuation{
			RunID: route.runID, MemberID: memberID, DrainedTools: parked.drained,
		})
		commit.Events = append(commit.Events, *parked.commit)
	}
	if err := commit.Pending.requireRoot(routes.root.runID); err != nil {
		return TreeBarrierCommit{}, fmt.Errorf("build pending interrupt set: %w", err)
	}
	return commit, validatePendingRunTree(commit.Pending, waiting)
}

func activeInterruptionsByMemberID(
	routes *executorRoutes,
	interruptions []MemberInterruption,
) (map[string][]MemberInterruption, error) {
	interruptionsByMemberID := make(map[string][]MemberInterruption, len(interruptions))
	for _, interruption := range interruptions {
		route := routes.byMember[interruption.MemberID]
		if route == nil || route.boundary != nil {
			return nil, fmt.Errorf("request source member %q has no active run", interruption.MemberID)
		}
		interruptionsByMemberID[interruption.MemberID] = append(
			interruptionsByMemberID[interruption.MemberID],
			interruption,
		)
	}
	return interruptionsByMemberID, nil
}
