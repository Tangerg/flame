package sessions

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type RollbackPlan struct {
	SessionID       identity.SessionID
	KeepMessages    int
	DropRunIDs      []identity.RunID
	PlanReplacement *plan.Replacement
}

type RollbackResult struct {
	Maintenance Maintenance
	Opening     *InputRecord
}

func (c *Coordinator) RollbackHistory(ctx context.Context, sessionID identity.SessionID, target ReviewedBoundary, basis HistoryBasis, complete operation.Reply[RollbackResult]) error {
	release, err := c.ClaimIdleSession(ctx, sessionID)
	if err != nil {
		return err
	}
	defer release()
	op, err := c.beginMaintenance(ctx, sessionID, basis, false)
	if err != nil {
		return err
	}
	boundary, err := c.resolveRollbackBoundary(ctx, sessionID, target)
	if err != nil {
		return err
	}
	return c.completeRollback(ctx, op, boundary, complete)
}

type resolvedRollbackBoundary struct {
	target       ReviewedBoundary
	keepMessages int
	drop         []identity.RunID
}

func (c *Coordinator) resolveRollbackBoundary(ctx context.Context, sessionID identity.SessionID, target ReviewedBoundary) (resolvedRollbackBoundary, error) {
	runs, err := c.runs.ListRuns(ctx, sessionID)
	if err != nil {
		return resolvedRollbackBoundary{}, err
	}
	boundary, err := transcript.Split(runs, transcript.Through, target.Through)
	if err != nil {
		return resolvedRollbackBoundary{}, err
	}
	keep, err := boundary.Kept.MessageCount()
	if err != nil {
		return resolvedRollbackBoundary{}, err
	}
	return resolvedRollbackBoundary{target: target, keepMessages: keep, drop: boundary.Dropped.RunIDs()}, nil
}

func (r resolvedRollbackBoundary) keepsHistory() bool { return len(r.drop) == 0 }

func (c *Coordinator) completeRollback(ctx context.Context, op Maintenance, boundary resolvedRollbackBoundary, complete operation.Reply[RollbackResult]) error {
	if boundary.keepsHistory() {
		return complete(ctx, func(ctx context.Context) (RollbackResult, error) {
			recorded, err := c.advanceOperation(ctx, op, Committed)
			return RollbackResult{Maintenance: recorded}, err
		})
	}
	return c.applyRollback(ctx, op.SessionID, boundary, func(ctx context.Context, change RollbackPlan) error {
		return complete(ctx, func(ctx context.Context) (RollbackResult, error) {
			var opening *InputRecord
			if !boundary.target.Opening.IsZero() {
				input, err := c.material.ReadInput(ctx, op.SessionID, op.PriorHistoryID, boundary.target.Opening)
				if err != nil {
					return RollbackResult{}, err
				}
				opening = &input
			}
			if err := c.writes.ApplyRollback(ctx, change); err != nil {
				return RollbackResult{}, err
			}
			recorded, err := c.advanceOperation(ctx, op, Committed)
			return RollbackResult{Maintenance: recorded, Opening: opening}, err
		})
	})
}

func (c *Coordinator) applyRollback(ctx context.Context, sessionID identity.SessionID, boundary resolvedRollbackBoundary, commit func(context.Context, RollbackPlan) error) error {
	replacement, err := c.boundaryPlanReplacement(ctx, sessionID, boundary.target.Through)
	if err != nil {
		return err
	}
	rollback := RollbackPlan{
		SessionID: sessionID, KeepMessages: boundary.keepMessages, DropRunIDs: boundary.drop, PlanReplacement: replacement,
	}
	return c.goals.WithSessionMutation(
		ctx,
		[]identity.SessionID{sessionID},
		func(ctx context.Context) error {
			if err := c.transientState.QuiesceSession(sessionID); err != nil {
				return fmt.Errorf("sessions: quiesce process-local session state before rollback: %w", err)
			}
			// Discarded before commit so a successful rollback never exposes the old copy; a
			// failed commit only costs scratch files the next Run re-copies.
			if err := c.sandbox.Discard(sessionID); err != nil {
				return fmt.Errorf("sessions: discard sandbox copy before history rollback: %w", err)
			}
			return c.titles.commitHistoryChange(ctx, sessionID, func(runID identity.RunID) bool { return slices.Contains(boundary.drop, runID) }, func() error {
				return commit(ctx, rollback)
			})
		},
		func(ctx context.Context) error {
			c.transientState.ForgetSessionContext(sessionID)
			c.publishAggregateMoved(sessionID, invalidation.SessionScope{}, boundary.drop)
			return nil
		},
	)
}
