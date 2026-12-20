package terminal

import (
	"context"
	"errors"
	"fmt"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type openedSession struct {
	snapshot      conversation.SessionSnapshot
	steer         runworkflow.SteerResult
	steerIssue    error
	rollbackIssue error
	deletionIssue error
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
			opened.deletionIssue = fmt.Errorf("recover session deletion: %w", err)
		}
		recovered, err := runworkflow.RecoverSteer(ctx, runtime, authoring, sessionID, policy)
		if err != nil {
			failure := fmt.Errorf("recover steer command: %w", err)
			if !mutation.OutcomeUnknown(err) {
				return openedSession{}, failure
			}
			opened.steerIssue = pendingInputIssue(recovered.Pending.CommandID(), failure)
		}
		opened.steer = recovered
		if pending, ok := authoring.PendingSessionRollback(sessionID); ok && pending.Restoration == nil {
			_, opened.rollbackIssue = policy.Delivery(pending.Replay, true)
			if opened.rollbackIssue == nil {
				opened.rollbackIssue = errors.New("use /rollback retry to request the original receipt")
			}
		}
	}
	snapshot, err := session.Open(ctx, runtime, sessionID, workspace)
	if err != nil {
		return openedSession{}, err
	}
	opened.snapshot = snapshot
	return opened, nil
}

func (o openedSession) recoveryNotices() []string {
	var notices []string
	if o.deletionIssue != nil {
		notices = append(notices, o.deletionIssue.Error())
	}
	if result := o.steer; result.Outcome() == mutation.Confirmed && result.Retired() {
		notices = append(notices, retiredSteerNotice(result))
	}
	if o.rollbackIssue != nil {
		notices = append(notices, rollbackOutcomeNotice(o.rollbackIssue))
	}
	return notices
}
