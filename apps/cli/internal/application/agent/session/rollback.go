package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type rollbackRuntime interface {
	RollbackSession(context.Context, conversation.RollbackSession) (conversation.RollbackResult, error)
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
}

type RollbackPreview struct {
	request    conversation.RollbackSession
	laterRoots int
}

type rollbackHistory interface {
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
	ReadSessionRuns(context.Context, string) ([]conversation.Run, error)
}

func PreviewRollback(ctx context.Context, history rollbackHistory, target conversation.RollbackTarget) (RollbackPreview, error) {
	snapshot, err := history.GetSession(ctx, target.SessionID)
	if err != nil {
		return RollbackPreview{}, err
	}
	if snapshot.Session.ID != target.SessionID {
		return RollbackPreview{}, errors.New("preview rollback: runtime returned another session")
	}
	last, _ := snapshot.LatestRun()
	request := conversation.RollbackSession{
		RollbackTarget: target, ExpectedLastRootRunID: last.ID,
		ExpectedWorkspacePath: snapshot.Session.Workspace.Path,
	}
	if err := request.Validate(); err != nil {
		return RollbackPreview{}, err
	}
	runs, err := history.ReadSessionRuns(ctx, target.SessionID)
	if err != nil {
		return RollbackPreview{}, err
	}
	var latestRootID string
	var roots, retainedRoots int
	for _, run := range runs {
		if !run.Lineage.IsRoot() {
			if run.ID == target.ToRunID {
				return RollbackPreview{}, fmt.Errorf("rollback run %s is not a root run", target.ToRunID)
			}
			continue
		}
		latestRootID = run.ID
		roots++
		if run.ID == target.ToRunID {
			retainedRoots = roots
		}
	}
	if latestRootID != request.ExpectedLastRootRunID {
		return RollbackPreview{}, conversation.ErrRevisionConflict
	}
	if target.ToRunID != "" && retainedRoots == 0 {
		return RollbackPreview{}, fmt.Errorf("%w: %s", conversation.ErrRunNotFound, target.ToRunID)
	}
	return RollbackPreview{request: request, laterRoots: roots - retainedRoots}, nil
}

func (p RollbackPreview) Target() conversation.RollbackTarget { return p.request.RollbackTarget }
func (p RollbackPreview) LaterRootCount() int                 { return p.laterRoots }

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
		ExpectedLastRootRunID: request.ExpectedLastRootRunID,
		ExpectedWorkspacePath: request.ExpectedWorkspacePath,
		StagedAt:              stagedAt, Replay: replay,
	}
	if err := store.StageSessionRollback(pending); err != nil {
		return RollbackResult{}, fmt.Errorf("stage session rollback: %w", err)
	}
	return SubmitRollback(ctx, runtime, store, pending, policy)
}

func SubmitRollback(ctx context.Context, runtime rollbackRuntime, store *workbench.Store, pending workbench.PendingSessionRollback, policy mutation.ReplayPolicy) (RollbackResult, error) {
	result, err := settleRollback(ctx, runtime, store, pending, policy)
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
	policy mutation.ReplayPolicy,
) (RollbackResult, error) {
	receipt, err := mutation.Submit(ctx, policy, pending.Replay, func(ctx context.Context) (conversation.RollbackResult, error) {
		if err := store.DispatchReady(); err != nil {
			return conversation.RollbackResult{}, err
		}
		return runtime.RollbackSession(ctx, pending.Request())
	})
	if err != nil {
		if rollbackRefused(err) {
			result := RollbackResult{Outcome: mutation.Rejected, Refusal: err}
			return result, store.RejectSessionRollback(pending.SessionID, pending.CommandID)
		}
		return RollbackResult{Outcome: mutation.Unknown}, fmt.Errorf("confirm original rollback: %w", err)
	}
	if err := receipt.Validate(); err != nil {
		return RollbackResult{Outcome: mutation.Unknown}, fmt.Errorf("validate rollback receipt: %w", err)
	}
	if receipt.Session.ID != pending.SessionID || (pending.Request().FilesOnly() && len(receipt.Dropped) != 0) {
		return RollbackResult{Outcome: mutation.Unknown}, errors.New("rollback receipt disagrees with the original command")
	}
	result := RollbackResult{Outcome: mutation.Confirmed}
	text, images := receipt.FirstOpeningDraft()
	restoration := workbench.RollbackDraft{DroppedCount: len(receipt.Dropped), OpeningText: text, OpeningImages: images}
	if err := store.ConfirmSessionRollback(pending.SessionID, pending.CommandID, restoration); err != nil {
		return result, fmt.Errorf("save rollback restoration: %w", err)
	}
	return result, nil
}

func rollbackRefused(err error) bool {
	if failure, ok := errors.AsType[*protocol.Failure](err); ok {
		switch failure.Problem().Type {
		case protocol.ErrRevisionConflict.Error(),
			protocol.ErrCheckpointUnavailable.Error(), protocol.ErrCheckpointConflict.Error(),
			protocol.ErrRunNotFound.Error(), protocol.ErrSessionNotFound.Error(), protocol.ErrSessionBusy.Error():
			return true
		}
		return false
	}
	return errors.Is(err, conversation.ErrRevisionConflict) || errors.Is(err, conversation.ErrRunNotFound) ||
		errors.Is(err, conversation.ErrSessionNotFound) || errors.Is(err, conversation.ErrSessionBusy) ||
		errors.Is(err, protocol.ErrCheckpointUnavailable) || errors.Is(err, protocol.ErrCheckpointConflict)
}
