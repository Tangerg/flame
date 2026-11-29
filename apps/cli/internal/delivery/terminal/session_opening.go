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
	steer         runworkflow.SteerRecovery
	steerIssue    error
	rollbackIssue error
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
		if err := session.RecoverDeletion(ctx, runtime, authoring, sessionID, policy, runtimeRecoveryBackoff); err != nil {
			return openedSession{}, fmt.Errorf("recover session deletion: %w", err)
		}
		recovered, err := runworkflow.RecoverSteer(ctx, runtime, authoring, sessionID, policy, runtimeRecoveryBackoff)
		if err != nil {
			failure := fmt.Errorf("recover steer command: %w", err)
			if !errors.Is(err, runworkflow.ErrSteerReplayUnavailable) {
				return openedSession{}, failure
			}
			opened.steerIssue = failure
		}
		opened.steer = recovered
		if err := session.RecoverRollback(ctx, runtime, authoring, sessionID, policy, runtimeRecoveryBackoff); err != nil {
			if !errors.Is(err, mutation.ErrReplayGuaranteeUnavailable) {
				return openedSession{}, fmt.Errorf("recover session rollback: %w", err)
			}
			opened.rollbackIssue = err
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
	if refused := o.steer.Refusal(); refused != nil {
		notices = append(notices, "steer recovery was refused and attachments returned to the draft · "+refused.Error())
	}
	if result, confirmed := o.steer.Accepted(); confirmed && result.Retired() {
		notices = append(notices, retiredSteerNotice(result))
	}
	if o.rollbackIssue != nil {
		notices = append(notices, rollbackOutcomeNotice(o.rollbackIssue))
	}
	return notices
}
