package sessions

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (c *Coordinator) DeleteSession(ctx context.Context, target DeleteTarget, complete operation.Reply[Removal]) error {
	id := target.SessionID
	var previous invalidation.SessionScope
	verify := func(ctx context.Context) error {
		entry, err := c.Info(ctx, id)
		if err != nil {
			return err
		}
		previous = invalidation.ScopeOf(entry.Session)
		return target.check(entry)
	}
	if err := verify(ctx); err != nil {
		return err
	}
	release, err := c.ClaimIdleSession(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	deletion, err := NewDeletePlan(id)
	if err != nil {
		return err
	}
	return c.goals.WithSessionMutation(ctx, []identity.SessionID{id},
		func(ctx context.Context) error {
			return c.titles.commitHistoryChange(ctx, id, func(identity.RunID) bool { return true }, func() error {
				if err := c.transientState.QuiesceSession(id); err != nil {
					return fmt.Errorf("sessions: quiesce process-local session state before delete: %w", err)
				}
				return complete(ctx, func(tx context.Context) (Removal, error) {
					// A title or history write can commit while the command is acquiring the gates.
					if err := verify(tx); err != nil {
						return Removal{}, err
					}
					if err := c.writes.ApplyDelete(tx, deletion); err != nil {
						return Removal{}, err
					}
					return Removal{ID: id, RemovedAt: c.now().UTC()}, nil
				})
			})
		},
		func(ctx context.Context) error {
			c.publishAggregateMoved(id, previous, nil)
			c.transientState.ForgetSessionContext(id)
			return c.retirer.retireCommitted(ctx, deletion.Retirement())
		})
}

func (c *Coordinator) RestoreSession(ctx context.Context, snapshot Snapshot, expected RestoreBasis, complete operation.Reply[Info]) error {
	sessionID := snapshot.Session.ID()
	releaseSession, err := c.ClaimIdleSession(ctx, sessionID)
	if err != nil {
		return err
	}
	defer releaseSession()
	release, err := c.claimWorkspace(snapshot.Session.Workspace())
	if err != nil {
		return err
	}
	defer release()
	current, err := c.CheckRestore(ctx, snapshot)
	if err != nil {
		return err
	}
	if current != expected {
		return ErrRestoreChanged
	}
	planReplacement, err := c.prepareRestoredPlanReplacement(ctx, sessionID, plan.Document{Steps: snapshot.Plan, Source: snapshot.PlanSource})
	if err != nil {
		return err
	}
	var restore RestorePlan
	return c.goals.WithSessionMutation(
		ctx,
		[]identity.SessionID{sessionID},
		func(ctx context.Context) error {
			return c.titles.commitHistoryChange(ctx, sessionID, func(identity.RunID) bool { return true }, func() error {
				replacement, err := c.prepareSessionRestore(ctx, snapshot.Session)
				if err != nil {
					return err
				}
				restore, err = newRestorePlan(snapshot, expected, replacement, planReplacement)
				if err != nil {
					return err
				}
				if err := c.transientState.QuiesceSession(sessionID); err != nil {
					return fmt.Errorf("sessions: quiesce process-local Session state before restore: %w", err)
				}
				return complete(ctx, func(tx context.Context) (Info, error) {
					return c.writes.ApplyRestore(tx, restore)
				})
			})
		},
		func(ctx context.Context) error {
			c.transientState.ForgetSessionContext(sessionID)
			prior, _ := restore.SessionReplacement().Expected()
			c.publishAggregateMoved(sessionID, invalidation.ScopeOf(prior), nil)
			if retirement, replaced := restore.Retirement(); replaced {
				return c.retirer.retireCommitted(ctx, retirement)
			}
			return nil
		},
	)
}

func (c *Coordinator) prepareSessionRestore(
	ctx context.Context,
	restored session.Session,
) (session.Replacement, error) {
	current, err := c.Get(ctx, restored.ID())
	if errors.Is(err, session.ErrNotFound) {
		return session.InitialReplacement(restored)
	}
	if err != nil {
		return session.Replacement{}, err
	}
	next, err := current.ReplaceWithRestore(restored, c.now())
	if err != nil {
		return session.Replacement{}, err
	}
	return session.NextReplacement(current, next)
}
