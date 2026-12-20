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

type forkRuntime interface {
	PreviewFork(context.Context, conversation.ForkSession) (protocol.Preview, error)
	ForkSession(context.Context, protocol.Preview, authoring.CommandID, mutation.Delivery) (conversation.Session, error)
}

type ForkResult struct {
	Session           conversation.Session
	LocalCleanupError error
}

func Fork(ctx context.Context, runtime forkRuntime, store *workbench.Store, request conversation.ForkSession, policy mutation.ReplayPolicy) (ForkResult, error) {
	if store == nil {
		return ForkResult{}, workbench.ErrUnavailable
	}
	if err := request.Validate(); err != nil {
		return ForkResult{}, err
	}
	pending, found, err := store.PendingSessionFork(request)
	if err != nil {
		return ForkResult{}, err
	}
	if !found {
		approval, err := runtime.PreviewFork(ctx, request)
		if err != nil {
			return ForkResult{}, err
		}
		guard, err := policy.NewGuard()
		if err != nil {
			return ForkResult{}, err
		}
		proposed := mutation.NewCommandID()
		pending, err = store.ReserveSessionFork(workbench.PendingSessionFork{
			Request: request, Preview: approval, CommandID: proposed, Replay: guard,
		})
		if err != nil {
			return ForkResult{}, fmt.Errorf("reserve session fork: %w", err)
		}
		found = pending.CommandID != proposed
	}
	mode, err := policy.Delivery(pending.Replay, found)
	if err != nil {
		return ForkResult{}, err
	}
	if err := store.DispatchReady(); err != nil {
		return ForkResult{}, err
	}
	child, err := runtime.ForkSession(ctx, pending.Preview, pending.CommandID, mode)
	if err != nil {
		if !mutation.DefinitelyRejected(err) {
			return ForkResult{}, fmt.Errorf("session fork outcome is unknown (repeat the original request to recover): %w", err)
		}
		return ForkResult{}, errors.Join(err, store.SettleSessionFork(pending))
	}
	return ForkResult{Session: child, LocalCleanupError: store.SettleSessionFork(pending)}, nil
}
