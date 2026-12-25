package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type openedSession struct {
	snapshot conversation.SessionSnapshot
	// unconfirmed tells of earlier changes that the Runtime has not answered.
	unconfirmed []string
}

func openTerminalSession(
	ctx context.Context,
	runtime Runtime,
	authoring *workbench.Store,
	policy mutation.ReplayPolicy,
	sessionID, workspace string,
) (openedSession, error) {
	var opened openedSession
	if sessionID != "" {
		if err := session.RecoverDeletion(ctx, runtime, authoring, sessionID, policy); err != nil {
			opened.unconfirmed = append(opened.unconfirmed, "an earlier deletion of this session is not confirmed: "+err.Error())
		}
		if pending, ok := authoring.PendingSessionRollback(sessionID); ok && pending.Restoration == nil {
			_, err := policy.Delivery(pending.Replay, true)
			opened.unconfirmed = append(opened.unconfirmed, rollbackOutcomeNotice(err))
		}
	}
	snapshot, err := session.Open(ctx, runtime, sessionID, workspace)
	if err != nil {
		return openedSession{}, err
	}
	opened.snapshot = snapshot
	return opened, nil
}
