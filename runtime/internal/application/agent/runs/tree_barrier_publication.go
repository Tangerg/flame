package runs

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type treeBarrierReduction struct {
	route  *executorRoute
	next   *reducer
	events []ProjectionEvent
}

type treeBarrierProjection struct {
	pending    Pending
	reductions []treeBarrierReduction
	commits    []EventCommit
}

func (t treePublisher) publishTreeBarrier(
	ctx context.Context,
	routes *executorRoutes,
	barrier TreeInterrupted,
	boundaryAt time.Time,
) error {
	var projection treeBarrierProjection
	committed, err := t.owner.commitInterrupt(ctx, func(interruptCtx context.Context) error {
		prepared, err := t.reduceTreeBarrier(routes, barrier, boundaryAt)
		if err != nil {
			return err
		}
		projection = prepared
		commit, err := newTreeBarrierCommit(
			newRunCommitID(), projection.pending, projection.commits, barrier.checkpoint,
		)
		if err != nil {
			return err
		}
		t.rootSpec.admission.BeginSettlement()
		return t.publications.barriers.CommitTreeBarrier(interruptCtx, commit)
	})
	if err != nil {
		return fmt.Errorf("runs: commit tree interrupt barrier: %w", err)
	}
	if !committed {
		return nil
	}
	for _, projected := range projection.reductions {
		projected.route.reducer = projected.next
		projected.route.boundary = boundaryParked
	}
	for _, projected := range projection.reductions {
		for _, event := range projected.events {
			if err := t.append(projected.route, event); err != nil {
				return err
			}
		}
	}
	for _, projected := range projection.reductions {
		t.publications.publishWaitingMoved(t.rootSpec.SessionID, projected.route.runID)
	}
	return nil
}

func (t treePublisher) reduceTreeBarrier(
	routes *executorRoutes,
	barrier TreeInterrupted,
	boundaryAt time.Time,
) (treeBarrierProjection, error) {
	if routes == nil || routes.root == nil {
		return treeBarrierProjection{}, errors.New("runs: publish tree barrier without a root executor route")
	}
	if err := barrier.validateFor(routes.root.member.MemberID, t.rootSpec.SessionID); err != nil {
		return treeBarrierProjection{}, err
	}
	interruptionsByMemberID, err := activeInterruptionsByMemberID(routes, barrier.interruptions)
	if err != nil {
		return treeBarrierProjection{}, err
	}
	activeRoutes, err := routes.unfinishedInPostorder()
	if err != nil {
		return treeBarrierProjection{}, err
	}

	projection := treeBarrierProjection{pending: Pending{
		ExecutorID: t.rootSpec.ExecutorID,
		CreatedAt:  boundaryAt,
	},
		reductions: make([]treeBarrierReduction, 0, len(activeRoutes)),
		commits:    make([]EventCommit, 0, len(activeRoutes)),
	}
	for _, route := range activeRoutes {
		next := route.reducer.clone()
		memberID := route.member.MemberID
		parked, err := next.park(interruptionsByMemberID[memberID], route.activeDuration(boundaryAt))
		if err != nil {
			return treeBarrierProjection{}, fmt.Errorf("runs: park Run %q: %w", route.runID, err)
		}
		if err := parked.validateRoute(route, t.rootSpec.SessionID); err != nil {
			return treeBarrierProjection{}, err
		}
		projection.pending.Interrupts = append(projection.pending.Interrupts, parked.interrupts...)
		projection.pending.Continuations = append(projection.pending.Continuations, Continuation{
			RunID: route.runID, MemberID: memberID, DrainedTools: parked.drained,
		})
		projection.reductions = append(projection.reductions, treeBarrierReduction{
			route: route, next: next, events: parked.events,
		})
		projection.commits = append(projection.commits, *parked.commit)
	}
	if err := projection.pending.requireRoot(routes.root.runID); err != nil {
		return treeBarrierProjection{}, fmt.Errorf("runs: build pending interrupt set: %w", err)
	}
	return projection, nil
}

func activeInterruptionsByMemberID(
	routes *executorRoutes,
	interruptions []MemberInterruption,
) (map[string][]MemberInterruption, error) {
	interruptionsByMemberID := make(map[string][]MemberInterruption, len(interruptions))
	for _, interruption := range interruptions {
		route := routes.byMember[interruption.MemberID]
		if route == nil || route.boundary.closed() {
			return nil, fmt.Errorf(
				"runs: request source member %q has no active Run",
				interruption.MemberID,
			)
		}
		interruptionsByMemberID[interruption.MemberID] = append(
			interruptionsByMemberID[interruption.MemberID],
			interruption,
		)
	}
	return interruptionsByMemberID, nil
}
