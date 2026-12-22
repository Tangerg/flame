package sessions

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type RollbackResult struct {
	Maintenance Maintenance
	Opening     *InputRecord
}

func (c *Coordinator) RollbackHistory(ctx context.Context, sessionID identity.SessionID, toRunID identity.RunID, basis RestoreBasis, complete operation.Reply[RollbackResult]) error {
	release, err := c.ClaimIdleSession(ctx, sessionID)
	if err != nil {
		return err
	}
	defer release()
	op, err := c.beginMaintenance(ctx, sessionID, basis, false)
	if err != nil {
		return err
	}
	boundary, err := c.resolveRollbackBoundary(ctx, sessionID, toRunID)
	if err != nil {
		return err
	}
	return c.completeRollback(ctx, op, boundary, complete)
}

type resolvedRollbackBoundary struct {
	timeline transcript.Boundary
}

func (c *Coordinator) resolveRollbackBoundary(ctx context.Context, sessionID identity.SessionID, toRunID identity.RunID) (resolvedRollbackBoundary, error) {
	runs, err := c.runs.ListRuns(ctx, sessionID)
	if err != nil {
		return resolvedRollbackBoundary{}, err
	}
	boundary, err := transcript.TimelineFromRuns(runs).BoundaryAt(toRunID)
	if err != nil {
		return resolvedRollbackBoundary{}, err
	}
	return resolvedRollbackBoundary{timeline: boundary}, nil
}

func (r resolvedRollbackBoundary) keepingHistory() resolvedRollbackBoundary {
	r.timeline.Dropped = nil
	return r
}

func (r resolvedRollbackBoundary) keepsHistory() bool { return len(r.timeline.Dropped) == 0 }

func (c *Coordinator) completeRollback(ctx context.Context, op Maintenance, boundary resolvedRollbackBoundary, complete operation.Reply[RollbackResult]) error {
	if boundary.keepsHistory() {
		return complete(ctx, func(tx context.Context) (RollbackResult, error) {
			recorded, err := c.advanceOperation(tx, op, Committed)
			return RollbackResult{Maintenance: recorded}, err
		})
	}
	return c.applyRollback(ctx, op.SessionID, boundary.timeline, func(ctx context.Context, plan RollbackPlan) error {
		return complete(ctx, func(tx context.Context) (RollbackResult, error) {
			// An early stop can leave the opening accepted but unapplied. The
			// transcript alone cannot reconstruct that draft.
			records, err := c.material.ReadInputs(tx, InputQuery{SessionID: op.SessionID, HistoryID: op.PriorHistoryID, IncludeBlocks: true})
			if err != nil {
				return RollbackResult{}, err
			}
			drop := make(map[identity.RunID]bool, len(boundary.timeline.Dropped))
			for _, node := range boundary.timeline.Dropped {
				drop[node.ID] = true
			}
			var opening *InputRecord
			for _, input := range records {
				if drop[input.RootRunID] && input.Origin == transcript.UserInputOpening {
					opening = &input
					break
				}
			}
			if err := c.writes.ApplyRollback(tx, plan); err != nil {
				return RollbackResult{}, err
			}
			recorded, err := c.advanceOperation(tx, op, Committed)
			return RollbackResult{Maintenance: recorded, Opening: opening}, err
		})
	})
}

func (c *Coordinator) applyRollback(ctx context.Context, sessionID identity.SessionID, boundary transcript.Boundary, commit func(context.Context, RollbackPlan) error) error {
	dropRunIDs := boundary.DroppedRunIDs()
	// Read the parked executions BEFORE the write-set consumes their interrupts — the
	// in-process executions still need canceling once the durable records are gone.
	parked, err := c.parkedExecutions(ctx, sessionID, dropRunIDs)
	if err != nil {
		return err
	}
	planReplacement, err := c.boundaryPlanReplacement(ctx, sessionID, boundary.KeepRunID)
	if err != nil {
		return err
	}
	rollback, err := newRollbackPlan(
		sessionID,
		boundary,
		parkedCheckpointRootIDs(parked),
		planReplacement,
	)
	if err != nil {
		return fmt.Errorf("sessions: prepare rollback: %w", err)
	}
	return c.goals.WithSessionMutation(
		ctx,
		[]identity.SessionID{sessionID},
		func(ctx context.Context) error {
			if err := c.transientState.QuiesceSession(sessionID); err != nil {
				return fmt.Errorf("sessions: quiesce process-local Session state before rollback: %w", err)
			}
			// Discarded before commit so a successful rollback never exposes the old copy; a
			// failed commit only costs scratch files the next Run re-copies.
			if err := c.sandbox.Discard(sessionID); err != nil {
				return fmt.Errorf("sessions: discard sandbox copy before history rollback: %w", err)
			}
			return c.titles.commitHistoryChange(ctx, sessionID, func(runID identity.RunID) bool { return slices.Contains(dropRunIDs, runID) }, func() error {
				return commit(ctx, rollback)
			})
		},
		func(ctx context.Context) error {
			c.transientState.ForgetSessionContext(sessionID)
			c.publishAggregateMoved(sessionID, invalidation.SessionScope{}, dropRunIDs)
			var cleanupErrs []error
			for _, r := range parked {
				if err := c.releaseExecution(ctx, r); err != nil {
					cleanupErrs = append(cleanupErrs, err)
				}
			}
			return errors.Join(cleanupErrs...)
		},
	)
}

func parkedCheckpointRootIDs(parked []RunExecutionBinding) []string {
	ids := make([]string, 0, len(parked))
	for _, binding := range parked {
		if binding.CheckpointRootID != "" {
			ids = append(ids, binding.CheckpointRootID)
		}
	}
	return ids
}
