package sessions

import (
	"context"
	"errors"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/google/uuid"
)

type WorktreeForkIntent struct {
	Checkout workspace.WorktreeFork
	Receipt  operation.ReplayClaim
	WriteID  uuid.UUID
}

type ForkPublication struct {
	History HistorySnapshot
	HasPlan bool
}

type worktreeForkJournal interface {
	AdmitWorktreeFork(context.Context, WorktreeForkIntent, ForkPlan) error
	PendingWorktreeFork(context.Context, operation.ReplayClaim) (WorktreeForkIntent, error)
	PendingWorktreeForks(context.Context) ([]WorktreeForkIntent, error)
	PublishWorktreeFork(context.Context, WorktreeForkIntent, session.Workspace, []byte, func(CatalogEntry) ([]byte, error)) (*ForkPublication, error)
}

type forkCheckoutWriter interface {
	WriteFork(context.Context, uuid.UUID, workspace.WorktreeFork) error
	ReadForkReceipt(uuid.UUID) (*workspace.ForkWriteReceipt, error)
	RetireReceipt(uuid.UUID) error
}

type WorktreeForks struct {
	sessions  *Coordinator
	worktrees *workspace.TaskWorktrees
	journal   worktreeForkJournal
	writer    forkCheckoutWriter
	encode    func(CatalogEntry) ([]byte, error)
}

func NewWorktreeForks(sessions *Coordinator, worktrees *workspace.TaskWorktrees, journal worktreeForkJournal, writer forkCheckoutWriter, encode func(CatalogEntry) ([]byte, error)) *WorktreeForks {
	return &WorktreeForks{sessions: sessions, worktrees: worktrees, journal: journal, writer: writer, encode: encode}
}

func (f *WorktreeForks) Fork(ctx context.Context, spec ForkSpec, approval WorktreeForkApproval, receipt operation.ReplayClaim) error {
	releaseSession, err := f.sessions.claimSessionMutation(ctx, spec.ParentID)
	if err != nil {
		return err
	}
	defer releaseSession()
	basis, err := f.sessions.readForkBasis(ctx, spec.ParentID, spec.FromRunID)
	if err != nil {
		return err
	}
	source := basis.source()
	checkout, release, err := f.worktrees.PrepareFork(ctx, source.Path, approval.ID, func(checkout workspace.WorktreeFork) error {
		digest, err := forkReviewDigest(spec, source, checkout)
		if err != nil {
			return err
		}
		if digest != approval.Digest {
			return workspace.ErrTaskWorktreeChanged
		}
		return nil
	})
	if err != nil {
		return err
	}
	defer release()
	plan, err := f.sessions.prepareFork(spec, basis, true)
	if err != nil {
		return err
	}
	writerID, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	intent := WorktreeForkIntent{Checkout: checkout, Receipt: receipt, WriteID: writerID}
	if err := f.journal.AdmitWorktreeFork(ctx, intent, plan); err != nil {
		return err
	}
	return f.settle(context.WithoutCancel(ctx), intent, true)
}

func (f *WorktreeForks) Resume(ctx context.Context, receipt operation.ReplayClaim, gitAvailable bool) error {
	intent, err := f.journal.PendingWorktreeFork(ctx, receipt)
	if err != nil {
		return err
	}
	return f.settle(context.WithoutCancel(ctx), intent, gitAvailable)
}

func (f *WorktreeForks) settle(ctx context.Context, intent WorktreeForkIntent, gitAvailable bool) error {
	receipt, err := f.writer.ReadForkReceipt(intent.WriteID)
	if err != nil {
		return err
	}
	if receipt == nil && gitAvailable {
		startErr := f.writer.WriteFork(ctx, intent.WriteID, intent.Checkout)
		receipt, err = f.writer.ReadForkReceipt(intent.WriteID)
		if err != nil {
			return errors.Join(err, startErr)
		}
		if receipt == nil && startErr != nil {
			return errors.Join(operation.ErrInProgress, startErr)
		}
	}
	if receipt == nil {
		return operation.ErrInProgress
	}
	return f.publish(ctx, intent, *receipt)
}

func (f *WorktreeForks) Recover(ctx context.Context, gitAvailable bool) error {
	pending, err := f.journal.PendingWorktreeForks(ctx)
	if err != nil {
		return err
	}
	for _, intent := range pending {
		switch err := f.settle(ctx, intent, gitAvailable); {
		case err == nil:
		case errors.Is(err, operation.ErrInProgress):
			if err != operation.ErrInProgress {
				slog.WarnContext(ctx, "admitted worktree fork remains pending", "worktree_id", intent.Checkout.ID, "error", err)
			}
		default:
			return err
		}
	}
	return nil
}

func (f *WorktreeForks) publish(ctx context.Context, intent WorktreeForkIntent, native workspace.ForkWriteReceipt) error {
	var bound session.Workspace
	if len(native.Refusal) == 0 {
		var err error
		bound, err = f.sessions.paths.Bind(intent.Checkout.Path)
		if err != nil {
			return errors.Join(operation.ErrOutcomePending, err)
		}
		if bound.Path() != intent.Checkout.Path {
			return errors.Join(operation.ErrOutcomePending, workspace.ErrTaskWorktreeChanged)
		}
	}
	published, err := f.journal.PublishWorktreeFork(ctx, intent, bound, native.Refusal, f.encode)
	if err != nil {
		return errors.Join(operation.ErrOutcomePending, err)
	}
	if published != nil {
		f.sessions.publishFork(published.History, published.HasPlan)
		f.worktrees.PublishCatalogChange()
	}
	if err := f.writer.RetireReceipt(intent.WriteID); err != nil {
		slog.ErrorContext(ctx, "retire published fork checkout receipt", "error", err)
	}
	return nil
}
