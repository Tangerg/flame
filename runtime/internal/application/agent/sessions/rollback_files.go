package sessions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

var (
	ErrCheckpointUnavailable       = errors.New("sessions: checkpoint unavailable")
	ErrCheckpointConflict          = errors.New("sessions: checkpoint restore conflicts with unarchived material")
	ErrRollbackRecoveryPending     = errors.New("sessions: file rollback recovery is pending")
	ErrCheckpointRestoreIncomplete = errors.New("sessions: checkpoint restore may be incomplete")
)

const mutationCleanupTimeout = 5 * time.Second

type RollbackReceiptEncoder func(ctx context.Context, owner string, result RollbackResult, cause error) ([]byte, error)

type rollbackAttempt uint8

const (
	recordingAttempt rollbackAttempt = iota + 1
	resumedAttempt
)

func (c *Coordinator) RollbackWorkspace(ctx context.Context, spec WorkspaceRollbackSpec, basis HistoryBasis, dispatch operation.Dispatch) error {
	if spec.ToRunID.IsZero() {
		return errors.New("sessions: file restore requires target Run")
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
		return fmt.Errorf("%w: working tree %q has a Run in flight", run.ErrSessionBusy, cwd)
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
	mutation := WorkspaceMutation{WorkspaceRollbackSpec: spec, CWD: cwd, Operation: op}
	recorded, err := c.mutations.Record(ctx, mutation)
	if err != nil {
		return err
	}
	attempt := resumedAttempt
	if recorded {
		attempt = recordingAttempt
	}
	c.publishSessionMoved(spec.SessionID)
	return c.restoreWorkspace(dispatch(), mutation, boundary, attempt)
}

func (c *Coordinator) resolveWorkspaceRollbackBoundary(ctx context.Context, spec WorkspaceRollbackSpec) (resolvedRollbackBoundary, error) {
	boundary, err := c.resolveRollbackBoundary(ctx, spec.SessionID, spec.ToRunID)
	if err != nil || spec.RestoreHistory {
		return boundary, err
	}
	return boundary.keepingHistory(), nil
}

func (c *Coordinator) restoreWorkspace(ctx context.Context, m WorkspaceMutation, boundary resolvedRollbackBoundary, attempt rollbackAttempt) error {
	defer c.publishSessionMoved(m.SessionID)
	if err := c.quiesceRollbackWorkspace(m.SessionID, m.CWD); err != nil {
		return c.refuseWorkspaceRollback(ctx, m, attempt, err)
	}
	observed, err := c.checkpoints.Review(ctx, m.SessionID, m.CWD, m.ToRunID)
	if err != nil {
		return c.refuseWorkspaceRollback(ctx, m, attempt, err)
	}
	// Once the target is present, commit the receipt without checking out
	// again. A third state may be a user's new work. Keep it fenced.
	alreadyApplied := attempt == resumedAttempt && observed.Before == m.Evidence.Target && observed.Target == m.Evidence.Target
	if !alreadyApplied {
		if observed != m.Evidence {
			return c.refuseWorkspaceRollback(ctx, m, attempt, ErrWorkspaceChanged)
		}
		if err := c.checkpoints.Restore(ctx, m.SessionID, m.CWD, m.ToRunID, m.Evidence); err != nil {
			if errors.Is(err, ErrCheckpointRestoreIncomplete) {
				c.transientState.ForgetWorkspace(m.CWD)
				return c.reconciliationPending(ctx, m, err)
			}
			return c.refuseWorkspaceRollback(ctx, m, attempt, err)
		}
	}
	c.transientState.ForgetWorkspace(m.CWD)
	if boundary.keepsHistory() {
		if err := c.sandbox.Discard(m.SessionID); err != nil {
			return c.reconciliationPending(ctx, m, err)
		}
	}
	err = c.completeRollback(ctx, m.Operation, boundary, func(ctx context.Context, write func(context.Context) (RollbackResult, error)) error {
		return c.mutations.Complete(ctx, m, func(tx context.Context) ([]byte, error) {
			result, err := write(tx)
			if err != nil {
				return nil, err
			}
			return c.rollbackReceipts(tx, m.Receipt.Owner, result, nil)
		})
	})
	if err != nil {
		return c.reconciliationPending(ctx, m, err)
	}
	return nil
}

func (c *Coordinator) quiesceRollbackWorkspace(sessionID identity.SessionID, cwd string) error {
	// Session shells can live in an isolated copy. Other Sessions can own
	// shells in the shared tree, so both scopes must stop before checkout.
	if err := c.transientState.QuiesceSession(sessionID); err != nil {
		return fmt.Errorf("sessions: quiesce process-local Session state before file rollback: %w", err)
	}
	if err := c.transientState.QuiesceWorkspace(cwd); err != nil {
		return fmt.Errorf("sessions: quiesce working tree before file rollback: %w", err)
	}
	return nil
}

func (c *Coordinator) refuseWorkspaceRollback(ctx context.Context, m WorkspaceMutation, attempt rollbackAttempt, cause error) error {
	if attempt != recordingAttempt {
		return c.reconciliationPending(ctx, m, cause)
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), mutationCleanupTimeout)
	defer cancel()
	err := c.mutations.Complete(cleanup, m, func(tx context.Context) ([]byte, error) {
		op, err := c.advanceOperation(tx, m.Operation, Failed)
		if err != nil {
			return nil, err
		}
		return c.rollbackReceipts(tx, m.Receipt.Owner, RollbackResult{Maintenance: op}, cause)
	})
	if err != nil {
		return c.reconciliationPending(ctx, m, errors.Join(cause, err))
	}
	return cause
}

func (c *Coordinator) RecoverWorkspaceMutations(ctx context.Context) error {
	pending, err := c.mutations.ListPending(ctx)
	if err != nil {
		return err
	}
	for _, m := range pending {
		if err := c.recoverWorkspaceRollback(ctx, m); err != nil && !errors.Is(err, ErrRollbackRecoveryPending) {
			return fmt.Errorf("sessions: recover rollback for %q: %w", m.SessionID, err)
		}
	}
	return nil
}

func (c *Coordinator) recoverWorkspaceRollback(ctx context.Context, m WorkspaceMutation) error {
	current, err := c.Get(ctx, m.SessionID)
	if err != nil {
		return err
	}
	if current.Workspace().Path() != m.CWD {
		return errors.New("sessions: retained rollback has a different working tree")
	}
	boundary, err := c.resolveWorkspaceRollbackBoundary(ctx, m.WorkspaceRollbackSpec)
	if err != nil {
		return err
	}
	return c.restoreWorkspace(ctx, m, boundary, resumedAttempt)
}

func (c *Coordinator) reconciliationPending(ctx context.Context, m WorkspaceMutation, cause error) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), mutationCleanupTimeout)
	defer cancel()
	if _, err := c.advanceOperation(cleanup, m.Operation, NeedsReconciliation); err != nil {
		return errors.Join(cause, err)
	}
	return errors.Join(ErrRollbackRecoveryPending, cause)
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
