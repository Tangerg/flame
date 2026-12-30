package sessions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var (
	ErrCheckpointUnavailable = errors.New("sessions: checkpoint unavailable")
	ErrCheckpointConflict    = errors.New("sessions: checkpoint restore conflicts with unarchived material")
)

type RollbackReceiptEncoder func(ctx context.Context, owner string, result RollbackResult, cause error) ([]byte, error)

func (c *Coordinator) RollbackWorkspace(ctx context.Context, spec WorkspaceRollbackSpec, basis HistoryBasis, dispatch operation.Dispatch) error {
	if spec.Boundary.Through.IsZero() {
		return errors.New("sessions: file restore requires target run")
	}
	release, claimed, err := c.admissions.AcquireWorkspaceRollback(ctx, spec.SessionID)
	if err != nil {
		return err
	}
	if !claimed {
		return run.ErrSessionBusy
	}
	defer release()

	current, err := c.Get(ctx, spec.SessionID)
	if err != nil {
		return err
	}
	cwd := current.Workspace().Path()
	releaseTree, claimed, err := c.admissions.AcquireWorkingTreeMutation(cwd)
	if err != nil {
		return err
	}
	if !claimed {
		return fmt.Errorf("%w: working tree %q has a run in flight", run.ErrSessionBusy, cwd)
	}
	defer releaseTree()

	boundary, err := c.resolveWorkspaceRollbackBoundary(ctx, spec)
	if err != nil {
		return err
	}
	op, err := c.beginMaintenance(ctx, spec.SessionID, basis, true)
	if err != nil {
		return err
	}
	mutation := WorkspaceMutation{WorkspaceRollbackSpec: spec, Workspace: current.Workspace(), Operation: op}
	if err := c.mutations.Record(ctx, mutation); err != nil {
		return err
	}
	c.publishSessionMoved(spec.SessionID)
	return c.finishRollback(dispatch(), mutation, boundary)
}

func (c *Coordinator) resolveWorkspaceRollbackBoundary(ctx context.Context, spec WorkspaceRollbackSpec) (resolvedRollbackBoundary, error) {
	boundary, err := c.resolveRollbackBoundary(ctx, spec.SessionID, spec.Boundary)
	if err != nil || spec.RestoreHistory {
		return boundary, err
	}
	return resolvedRollbackBoundary{}, nil
}

// A recorded rollback ends as committed or as failed. Only a stopping Runtime or
// a database that refuses both leaves it for the next attempt, which goes on
// from what the working tree holds.
func (c *Coordinator) finishRollback(ctx context.Context, m WorkspaceMutation, boundary resolvedRollbackBoundary) error {
	defer c.publishSessionMoved(m.SessionID)
	err := c.restoreWorkspace(ctx, m, boundary)
	if err == nil {
		err = c.completeRollback(ctx, m.Operation, boundary, func(ctx context.Context, write func(context.Context) (RollbackResult, error)) error {
			return c.mutations.Complete(ctx, m, func(ctx context.Context) ([]byte, error) {
				result, err := write(ctx)
				if err != nil {
					return nil, err
				}
				return c.rollbackReceipts(ctx, m.Receipt.Owner, result, nil)
			})
		})
	}
	if err == nil || ctx.Err() != nil {
		return err
	}
	return c.refuseWorkspaceRollback(ctx, m, err)
}

func (c *Coordinator) restoreWorkspace(ctx context.Context, m WorkspaceMutation, boundary resolvedRollbackBoundary) error {
	if err := c.RequireWorkspace(m.Workspace); err != nil {
		if errors.Is(err, workspace.ErrCWDUnavailable) {
			return fmt.Errorf("%w: %w", ErrWorkspaceChanged, err)
		}
		return err
	}
	if err := c.quiesceRollbackWorkspace(m.SessionID, m.Workspace.Path()); err != nil {
		return err
	}
	err := c.checkpoints.Restore(ctx, m.SessionID, m.Workspace, m.Boundary.Through, m.Evidence)
	c.transientState.ForgetWorkspace(m.Workspace.Path())
	if err != nil || !boundary.keepsHistory() {
		return err
	}
	return c.sandbox.Discard(m.SessionID)
}

func (c *Coordinator) quiesceRollbackWorkspace(sessionID identity.SessionID, cwd string) error {
	// Session shells can live in an isolated copy. Other Sessions can own
	// shells in the shared tree, so both scopes must stop before checkout.
	if err := c.transientState.QuiesceSession(sessionID); err != nil {
		return fmt.Errorf("sessions: quiesce process-local session state before file rollback: %w", err)
	}
	if err := c.transientState.QuiesceWorkspace(cwd); err != nil {
		return fmt.Errorf("sessions: quiesce working tree before file rollback: %w", err)
	}
	return nil
}

func (c *Coordinator) refuseWorkspaceRollback(ctx context.Context, m WorkspaceMutation, cause error) error {
	err := c.mutations.Complete(ctx, m, func(ctx context.Context) ([]byte, error) {
		op, err := c.advanceOperation(ctx, m.Operation, Failed)
		if err != nil {
			return nil, err
		}
		return c.rollbackReceipts(ctx, m.Receipt.Owner, RollbackResult{Maintenance: op}, cause)
	})
	return errors.Join(cause, err)
}

func (c *Coordinator) RecoverWorkspaceMutations(ctx context.Context) error {
	pending, err := c.mutations.ListPending(ctx)
	if err != nil {
		return err
	}
	for _, m := range pending {
		if err := c.recoverWorkspaceRollback(ctx, m); err != nil {
			slog.WarnContext(ctx, "interrupted file rollback did not complete", "session_id", m.SessionID, "error", err)
		}
	}
	return ctx.Err()
}

func (c *Coordinator) recoverWorkspaceRollback(ctx context.Context, m WorkspaceMutation) error {
	current, err := c.Get(ctx, m.SessionID)
	if err != nil {
		return err
	}
	if current.Workspace() != m.Workspace {
		return c.refuseWorkspaceRollback(ctx, m, ErrWorkspaceChanged)
	}
	boundary, err := c.resolveWorkspaceRollbackBoundary(ctx, m.WorkspaceRollbackSpec)
	if err != nil {
		return err
	}
	return c.finishRollback(ctx, m, boundary)
}

func (c *Coordinator) ResumeRollback(ctx context.Context, receipt WorkspaceRollbackReceipt) error {
	pending, err := c.mutations.ListPending(ctx)
	if err != nil {
		return err
	}
	for _, m := range pending {
		if m.Receipt == receipt {
			return c.recoverWorkspaceRollback(ctx, m)
		}
	}
	return ErrOperationNotFound
}
