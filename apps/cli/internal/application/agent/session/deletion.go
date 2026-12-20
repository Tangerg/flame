package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type deletionRuntime interface {
	DeleteSession(context.Context, conversation.DeleteSession) error
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
}

type ConfirmedDeletion struct {
	LocalCleanupError error
}

type deletionSettlement struct {
	outcome mutation.Outcome
	failure error
	cleanup error
}

func DeleteCurrent(ctx context.Context, runtime deletionRuntime, store *workbench.Store, sessionID string, policy mutation.ReplayPolicy) (ConfirmedDeletion, error) {
	if store == nil {
		return ConfirmedDeletion{}, workbench.ErrUnavailable
	}
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return ConfirmedDeletion{}, err
	}
	if pending, exists := store.PendingSessionDeletion(sessionID); exists {
		return finishDelete(ctx, runtime, store, pending, policy)
	}
	current, err := runtime.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, conversation.ErrSessionNotFound) {
			return ConfirmedDeletion{LocalCleanupError: store.RetireSessionState(sessionID)}, nil
		}
		return ConfirmedDeletion{}, err
	}
	return Delete(ctx, runtime, store, current.Session, policy)
}

func Delete(ctx context.Context, runtime deletionRuntime, store *workbench.Store, reviewed conversation.Session, policy mutation.ReplayPolicy) (ConfirmedDeletion, error) {
	if store == nil {
		return ConfirmedDeletion{}, workbench.ErrUnavailable
	}
	sessionID := reviewed.ID
	pending, exists := store.PendingSessionDeletion(sessionID)
	if !exists {
		replayGuard, err := policy.NewGuard()
		if err != nil {
			return ConfirmedDeletion{}, err
		}
		request := reviewed.Deletion(mutation.NewCommandID())
		pending, err = store.StageSessionDeletion(request, replayGuard)
		if err != nil {
			return ConfirmedDeletion{}, fmt.Errorf("stage session deletion: %w", err)
		}
	}
	return finishDelete(ctx, runtime, store, pending, policy)
}

func finishDelete(ctx context.Context, runtime deletionRuntime, store *workbench.Store, pending workbench.PendingSessionDeletion, policy mutation.ReplayPolicy) (ConfirmedDeletion, error) {
	settled := settlePendingDeletion(ctx, runtime, store, pending, policy, true)
	switch settled.outcome {
	case mutation.Confirmed:
		return ConfirmedDeletion{LocalCleanupError: settled.cleanup}, nil
	case mutation.Unknown:
		return ConfirmedDeletion{}, fmt.Errorf("session deletion outcome is unknown (original request saved for recovery): %w", settled.failure)
	default:
		return ConfirmedDeletion{}, errors.Join(settled.failure, settled.cleanup)
	}
}

func settlePendingDeletion(
	ctx context.Context,
	runtime deletionRuntime,
	store *workbench.Store,
	pending workbench.PendingSessionDeletion,
	policy mutation.ReplayPolicy,
	dispatch bool,
) (settled deletionSettlement) {
	if dispatch && policy.Replayable(pending.Replay) {
		settled.outcome, settled.failure = settleDeletion(ctx, runtime, store, pending.DeleteSession, pending.Replay, policy)
	} else {
		settled.outcome, settled.failure = observeDeletion(ctx, runtime, pending.SessionID, pending.Replay, policy)
	}
	switch settled.outcome {
	case mutation.Confirmed:
		settled.cleanup = store.ConfirmSessionDeletion(pending.SessionID, pending.CommandID)
	case mutation.Rejected:
		settled.cleanup = store.RejectSessionDeletion(pending.SessionID, pending.CommandID)
	}
	return settled
}

func settleDeletion(
	ctx context.Context,
	runtime deletionRuntime,
	store *workbench.Store,
	request conversation.DeleteSession,
	replayGuard authoring.ReplayGuard,
	policy mutation.ReplayPolicy,
) (mutation.Outcome, error) {
	_, err := mutation.Submit(ctx, policy, replayGuard, func(ctx context.Context) (struct{}, error) {
		if err := store.DispatchReady(); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, runtime.DeleteSession(ctx, request)
	})
	if err == nil || errors.Is(err, conversation.ErrSessionNotFound) {
		return mutation.Confirmed, nil
	}
	if mutation.OutcomeUnknown(err) {
		outcome, resolveErr := observeDeletion(ctx, runtime, request.SessionID, replayGuard, policy)
		if outcome != mutation.Unknown {
			return outcome, resolveErr
		}
		return mutation.Unknown, errors.Join(err, resolveErr)
	}
	return mutation.Rejected, err
}

func RecoverDeletion(
	ctx context.Context,
	runtime deletionRuntime,
	store *workbench.Store,
	sessionID string,
	policy mutation.ReplayPolicy,
) error {
	pending, exists := store.PendingSessionDeletion(sessionID)
	if !exists {
		return nil
	}
	settled := settlePendingDeletion(ctx, runtime, store, pending, policy, false)
	if settled.outcome == mutation.Unknown || settled.cleanup != nil {
		return errors.Join(settled.failure, settled.cleanup)
	}
	return nil
}

func observeDeletion(
	ctx context.Context,
	runtime deletionRuntime,
	sessionID string,
	replayGuard authoring.ReplayGuard,
	policy mutation.ReplayPolicy,
) (mutation.Outcome, error) {
	if !policy.SameStore(replayGuard) {
		return mutation.Unknown, errors.New("session deletion belongs to another runtime")
	}
	_, err := runtime.GetSession(ctx, sessionID)
	if errors.Is(err, conversation.ErrSessionNotFound) {
		return mutation.Confirmed, nil
	}
	if err != nil {
		return mutation.Unknown, fmt.Errorf("read deletion outcome: %w", err)
	}
	if policy.Replayable(replayGuard) {
		return mutation.Unknown, fmt.Errorf("%w: session still exists; repeat the original deletion to retry", authoring.ErrCommandOutcomeUnknown)
	}
	return mutation.Rejected, errors.New("the original deletion can no longer be replayed and the session still exists")
}
