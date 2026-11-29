package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type forkRuntime interface {
	ForkSession(context.Context, conversation.ForkSession, authoring.CommandID) (conversation.Session, error)
}

type ForkResult struct {
	Session           conversation.Session
	LocalCleanupError error
}

func Fork(ctx context.Context, runtime forkRuntime, store *workbench.Store, request conversation.ForkSession, policy mutation.ReplayPolicy) (ForkResult, error) {
	if store == nil {
		return ForkResult{}, workbench.ErrUnavailable
	}
	guard, err := policy.NewGuard()
	if err != nil {
		return ForkResult{}, err
	}
	pending, err := store.ReserveSessionFork(workbench.PendingSessionFork{
		Request: request, CommandID: mutation.NewCommandID(), Replay: guard,
	})
	if err != nil {
		return ForkResult{}, fmt.Errorf("reserve session fork: %w", err)
	}
	child, err := mutation.ConfirmAdmitted(ctx, mutation.AcknowledgementBackoff(), mutation.ReplayAdmission(policy, pending.Replay),
		func(ctx context.Context) (conversation.Session, error) {
			if err := store.DispatchReady(); err != nil {
				return conversation.Session{}, err
			}
			return runtime.ForkSession(ctx, pending.Request, pending.CommandID)
		})
	if err != nil {
		if failure, ok := errors.AsType[*protocol.Failure](err); !ok || !failure.RPCData().RecordedOutcome {
			return ForkResult{}, fmt.Errorf("session fork outcome is unknown (repeat the original request to recover): %w", err)
		}
		return ForkResult{}, errors.Join(err, store.SettleSessionFork(pending))
	}
	return ForkResult{Session: child, LocalCleanupError: store.SettleSessionFork(pending)}, nil
}
