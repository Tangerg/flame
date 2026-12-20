package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type deletionRuntime interface {
	DeleteSession(context.Context, conversation.DeleteSession, mutation.Delivery) error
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
		return finishDelete(ctx, runtime, store, pending, policy, true)
	}
	current, err := runtime.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, conversation.ErrNotFound) {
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
	return finishDelete(ctx, runtime, store, pending, policy, exists)
}

func finishDelete(ctx context.Context, runtime deletionRuntime, store *workbench.Store, pending workbench.PendingSessionDeletion, policy mutation.ReplayPolicy, retained bool) (ConfirmedDeletion, error) {
	mode, err := policy.Delivery(pending.Replay, retained)
	if err != nil {
		return ConfirmedDeletion{}, err
	}
	// An expired explicit delete cannot be sent again. Only a durable
	// retirement can rule out its late arrival before the next confirmation.
	if mode == mutation.ObserveOnly {
		mode = mutation.RetireIfAbsent
	}
	settled := settlePendingDeletion(ctx, runtime, store, pending, mode)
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
	mode mutation.Delivery,
) (settled deletionSettlement) {
	if mode != mutation.ObserveOnly {
		if err := store.DispatchReady(); err != nil {
			return deletionSettlement{outcome: mutation.Unknown, failure: err}
		}
	}
	err := runtime.DeleteSession(ctx, pending.DeleteSession, mode)
	switch {
	case err == nil:
		settled.outcome = mutation.Confirmed
	case mutation.DefinitelyRejected(err):
		settled.outcome = mutation.Rejected
		settled.failure = err
		if mode == mutation.RetireIfAbsent && errors.Is(err, protocol.ErrCommandRetired) {
			if _, readErr := runtime.GetSession(ctx, pending.SessionID); readErr == nil {
				settled.failure = fmt.Errorf("the previous deletion was retired and the session still exists; confirm deletion again: %w", err)
			} else if !errors.Is(readErr, conversation.ErrNotFound) {
				settled.failure = errors.Join(err, readErr)
			}
		}
	default:
		settled.outcome = mutation.Unknown
		settled.failure = err
	}
	switch settled.outcome {
	case mutation.Confirmed:
		settled.cleanup = store.ConfirmSessionDeletion(pending.SessionID, pending.CommandID)
	case mutation.Rejected:
		settled.cleanup = store.RejectSessionDeletion(pending.SessionID, pending.CommandID)
	}
	return settled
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
	if !policy.SameStore(pending.Replay) {
		return mutation.ErrReplayGuaranteeUnavailable
	}
	settled := settlePendingDeletion(ctx, runtime, store, pending, mutation.ObserveOnly)
	if settled.outcome == mutation.Unknown || settled.cleanup != nil {
		return errors.Join(settled.failure, settled.cleanup)
	}
	return nil
}
