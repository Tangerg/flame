package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type rollbackRuntime interface {
	RollbackSession(conversation.RollbackSession) mutation.Delivery[conversation.RollbackRestoration]
}

// Rollback leaves what it gives back in the store, for whoever opens the
// session next.
func Rollback(ctx context.Context, runtime rollbackRuntime, store *workbench.Store, command mutation.Command, request conversation.RollbackSession) error {
	pending := workbench.PendingRollback{Command: command, Request: request}
	if err := store.StageRollback(pending); err != nil {
		return err
	}
	return settleRollback(ctx, store, pending, runtime.RollbackSession(request).Begin)
}

func ResumeRollback(ctx context.Context, runtime rollbackRuntime, store *workbench.Store, pending workbench.PendingRollback) error {
	return settleRollback(ctx, store, pending, runtime.RollbackSession(pending.Request).Resume)
}

func settleRollback(ctx context.Context, store *workbench.Store, pending workbench.PendingRollback, attempt func(context.Context, mutation.Command) (conversation.RollbackRestoration, error)) error {
	restored, err := attempt(ctx, pending.Command)
	switch {
	case errors.Is(err, mutation.ErrOutcomeUnknown):
		return err
	case err != nil:
		return errors.Join(err, store.RetireRollback(pending.Request.SessionID, pending.ID))
	}
	if err := store.ConfirmRollback(pending.Request.SessionID, pending.ID, restored); err != nil {
		// The next attempt reads the same answer again.
		return mutation.Unsettled(fmt.Errorf("save what the rollback gave back: %w", err))
	}
	return nil
}
