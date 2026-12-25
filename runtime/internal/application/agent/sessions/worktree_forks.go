package sessions

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"

	"github.com/google/uuid"
)

type ForkEncoder func(context.Context, ForkResult) ([]byte, error)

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
	PublishWorktreeFork(context.Context, WorktreeForkIntent, session.Workspace, []byte, ForkEncoder) (*ForkPublication, error)
}

type forkCheckoutWriter interface {
	// ErrInProgress says that the checkout was admitted and has not ended. Any
	// other error says that it was never admitted, so nothing happened.
	WriteFork(context.Context, uuid.UUID, workspace.WorktreeFork) (refusal []byte, err error)
	RetireReceipt(uuid.UUID) error
}

type WorktreeForks struct {
	sessions  *Coordinator
	worktrees *workspace.TaskWorktrees
	journal   worktreeForkJournal
	writer    forkCheckoutWriter
	encode    ForkEncoder
	refuse    func(error) ([]byte, error)
}

func NewWorktreeForks(sessions *Coordinator, worktrees *workspace.TaskWorktrees, journal worktreeForkJournal, writer forkCheckoutWriter, encode ForkEncoder, refuse func(error) ([]byte, error)) *WorktreeForks {
	return &WorktreeForks{sessions: sessions, worktrees: worktrees, journal: journal, writer: writer, encode: encode, refuse: refuse}
}

func (f *WorktreeForks) Fork(ctx context.Context, spec ForkSpec, approval WorktreeForkApproval, submission operation.WorkflowSubmission) error {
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
	plan, err := f.sessions.prepareFork(ctx, spec, basis)
	if err != nil {
		return err
	}
	writerID, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	intent := WorktreeForkIntent{Checkout: checkout, Receipt: submission.Receipt, WriteID: writerID}
	if err := f.journal.AdmitWorktreeFork(ctx, intent, plan); err != nil {
		return err
	}
	return f.settle(submission.Dispatch(), intent)
}

func (f *WorktreeForks) Resume(ctx context.Context, receipt operation.ReplayClaim) error {
	intent, err := f.journal.PendingWorktreeFork(ctx, receipt)
	if err != nil {
		return err
	}
	return f.settle(ctx, intent)
}

// An admitted fork ends with its child, or with the reason there is none.
func (f *WorktreeForks) settle(ctx context.Context, intent WorktreeForkIntent) error {
	refusal, err := f.writer.WriteFork(ctx, intent.WriteID, intent.Checkout)
	switch {
	case errors.Is(err, operation.ErrInProgress):
		return err
	case err != nil:
		return f.publishRefusal(ctx, intent, err)
	case len(refusal) != 0:
		return f.publish(ctx, intent, session.Workspace{}, refusal)
	}
	bound, err := f.sessions.paths.Bind(intent.Checkout.Path)
	if err != nil || bound.Path() != intent.Checkout.Path {
		return f.publishRefusal(ctx, intent, errors.Join(workspace.ErrTaskWorktreeChanged, err))
	}
	return f.publish(ctx, intent, bound, nil)
}

func (f *WorktreeForks) Recover(ctx context.Context) error {
	pending, err := f.journal.PendingWorktreeForks(ctx)
	if err != nil {
		return err
	}
	for _, intent := range pending {
		if err := f.settle(ctx, intent); err != nil && !errors.Is(err, operation.ErrInProgress) {
			return err
		}
	}
	return nil
}

func (f *WorktreeForks) publishRefusal(ctx context.Context, intent WorktreeForkIntent, cause error) error {
	refusal, err := f.refuse(cause)
	if err != nil {
		return err
	}
	return f.publish(ctx, intent, session.Workspace{}, refusal)
}

func (f *WorktreeForks) publish(ctx context.Context, intent WorktreeForkIntent, bound session.Workspace, refusal []byte) error {
	published, err := f.journal.PublishWorktreeFork(ctx, intent, bound, refusal, f.encode)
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
