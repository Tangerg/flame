package terminal

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type openedSession struct {
	snapshot conversation.SessionSnapshot
	// unconfirmed tells of earlier changes that the Runtime has not answered.
	unconfirmed []string
}

func openTerminalSession(ctx context.Context, runtime Runtime, authoring *workbench.Store, sessionID, workspace string) (openedSession, error) {
	var opened openedSession
	if sessionID != "" {
		deleted, err := runtime.SettleDeletion(ctx, sessionID)
		if deleted {
			err = errors.Join(err, authoring.ForgetSession(sessionID))
		}
		if err != nil {
			opened.unconfirmed = append(opened.unconfirmed, "an earlier deletion of this session is not confirmed: "+err.Error())
		}
		if _, pending := authoring.PendingRollback(sessionID); pending {
			opened.unconfirmed = append(opened.unconfirmed, rollbackOutcomeNotice(nil))
		}
	}
	snapshot, err := session.Open(ctx, runtime, sessionID, workspace)
	if err != nil {
		return openedSession{}, err
	}
	opened.snapshot = snapshot
	return opened, nil
}
