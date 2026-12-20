package session

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type rollbackRuntime interface {
	RollbackSession(context.Context, conversation.RollbackSession, mutation.Delivery) (conversation.RollbackRestoration, error)
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
}

type RollbackPreview struct{ request conversation.RollbackSession }
type rollbackHistory interface {
	ReviewRollback(context.Context, conversation.RollbackTarget) (conversation.RollbackSession, error)
}

func PreviewRollback(ctx context.Context, history rollbackHistory, target conversation.RollbackTarget) (RollbackPreview, error) {
	request, err := history.ReviewRollback(ctx, target)
	if err != nil {
		return RollbackPreview{}, err
	}
	if err := request.Validate(); err != nil {
		return RollbackPreview{}, err
	}
	return RollbackPreview{request: request}, nil
}
func (p RollbackPreview) Target() conversation.RollbackTarget { return p.request.RollbackTarget }
func (p RollbackPreview) LaterRootCount() int                 { return p.request.Removed }

type RollbackResult struct {
	Outcome  mutation.Outcome
	Snapshot conversation.SessionSnapshot
	Refusal  error
}

func Rollback(
	ctx context.Context,
	runtime rollbackRuntime,
	store *workbench.Store,
	preview RollbackPreview,
	policy mutation.ReplayPolicy,
) (RollbackResult, error) {
	if store == nil {
		return RollbackResult{}, workbench.ErrUnavailable
	}
	stagedAt := policy.Now()
	replay, err := policy.NewGuardAt(stagedAt)
	if err != nil {
		return RollbackResult{}, err
	}
	request := preview.request
	pending := workbench.PendingSessionRollback{
		CommandID: mutation.NewCommandID(), SessionID: request.SessionID,
		ToRunID: request.ToRunID, Scope: request.Scope,
		Preview: request.Preview, Removed: request.Removed,
		StagedAt: stagedAt, Replay: replay,
	}
	if err := store.StageSessionRollback(pending); err != nil {
		return RollbackResult{}, fmt.Errorf("stage session rollback: %w", err)
	}
	return submitRollback(ctx, runtime, store, pending, policy, false)
}

func RecoverRollback(ctx context.Context, runtime rollbackRuntime, store *workbench.Store, pending workbench.PendingSessionRollback, policy mutation.ReplayPolicy) (RollbackResult, error) {
	return submitRollback(ctx, runtime, store, pending, policy, true)
}

func submitRollback(ctx context.Context, runtime rollbackRuntime, store *workbench.Store, pending workbench.PendingSessionRollback, policy mutation.ReplayPolicy, retained bool) (RollbackResult, error) {
	mode, err := policy.Delivery(pending.Replay, retained)
	if err != nil {
		return RollbackResult{Outcome: mutation.Unknown}, err
	}
	result, err := settleRollback(ctx, runtime, store, pending, mode)
	if err != nil || result.Outcome != mutation.Confirmed {
		return result, err
	}
	result.Snapshot, err = runtime.GetSession(ctx, pending.SessionID)
	return result, err
}

func settleRollback(
	ctx context.Context,
	runtime rollbackRuntime,
	store *workbench.Store,
	pending workbench.PendingSessionRollback,
	mode mutation.Delivery,
) (RollbackResult, error) {
	if err := store.DispatchReady(); err != nil {
		return RollbackResult{Outcome: mutation.Unknown}, err
	}
	restoration, err := runtime.RollbackSession(ctx, pending.Request(), mode)
	if err != nil {
		if mutation.DefinitelyRejected(err) {
			result := RollbackResult{Outcome: mutation.Rejected, Refusal: err}
			return result, store.RejectSessionRollback(pending.SessionID, pending.CommandID)
		}
		return RollbackResult{Outcome: mutation.Unknown}, fmt.Errorf("confirm original rollback: %w", err)
	}
	result := RollbackResult{Outcome: mutation.Confirmed}
	if err := store.ConfirmSessionRollback(pending.SessionID, pending.CommandID, restoration); err != nil {
		return result, fmt.Errorf("save rollback restoration: %w", err)
	}
	return result, nil
}
