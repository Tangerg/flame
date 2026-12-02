package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (l *sessionLifecycle) prepareSessionRollback(argument string) error {
	if strings.TrimSpace(argument) == "retry" {
		pending, ok := l.workbench.PendingSessionRollback(l.state.current.ID)
		if !ok || pending.Restoration != nil {
			return errors.New("no unconfirmed rollback for this session")
		}
		l.runSessionChange("retrying the original rollback", func(ctx context.Context) (rollbackSettlement, error) {
			result, err := session.SubmitRollback(ctx, l.runtime, l.workbench, pending, l.replayPolicy)
			return rollbackSettlement{result: result, err: err}, nil
		}, l.applyRollbackSettlement)
		return nil
	}
	request, err := parseRollbackArgument(l.state.current.ID, argument)
	if err != nil {
		return err
	}
	if request.RestoresFiles() {
		if err := l.root.requireRuntimeFeature(protocol.FeatureCheckpoints); err != nil {
			return err
		}
	}
	l.root.message("previewing rollback")
	started := l.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (rollbackPreview, error) {
			snapshot, err := l.runtime.GetSession(ctx, request.SessionID)
			if err != nil {
				return rollbackPreview{}, err
			}
			expected, _ := snapshot.LatestRun()
			snapshot.Runs, err = l.runtime.ReadSessionRuns(ctx, request.SessionID)
			if err != nil {
				return rollbackPreview{}, err
			}
			if current, _ := snapshot.LatestRun(); current.ID != expected.ID {
				return rollbackPreview{}, conversation.ErrRevisionConflict
			}
			return previewRollback(snapshot, request)
		},
		func(preview rollbackPreview, err error) {
			if err != nil {
				l.root.message("preview rollback failed: " + err.Error())
				return
			}
			l.confirm.ask(
				"Rollback session",
				preview.Description()+" This cannot be undone.",
				"Rollback permanently",
				"",
				func() { l.rollbackSession(preview) },
			)
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}

type rollbackPreview struct {
	request    conversation.RollbackTarget
	settlement session.RollbackPreview
}

func previewRollback(snapshot conversation.SessionSnapshot, request conversation.RollbackTarget) (rollbackPreview, error) {
	settlement, err := session.PreviewRollback(snapshot, request)
	return rollbackPreview{request: request, settlement: settlement}, err
}

func (r rollbackPreview) Description() string {
	boundary := "the empty-session boundary"
	if r.request.ToRunID != "" {
		boundary = shortIdentity(r.request.ToRunID)
	}
	if r.request.FilesOnly() {
		return fmt.Sprintf("Restore checkpointed files to %s while keeping chat history? Ignored and oversized files are not archived; conflicting unarchived content blocks restore.", boundary)
	}
	if r.request.RestoresFiles() {
		return fmt.Sprintf("Restore checkpointed files to %s, then remove %d later runs? Ignored and oversized files are not archived; conflicting unarchived content blocks restore. Partial failures retain recovery intent.", boundary, r.settlement.DroppedCount())
	}
	return fmt.Sprintf("Restore %s to %s and remove %d later runs?", r.request.Scope, boundary, r.settlement.DroppedCount())
}

type rollbackSettlement struct {
	result session.RollbackResult
	err    error
}

func (l *sessionLifecycle) rollbackSession(preview rollbackPreview) {
	l.runSessionChange("rolling back session",
		func(ctx context.Context) (rollbackSettlement, error) {
			result, err := session.Rollback(
				ctx, l.runtime, l.workbench, preview.settlement,
				l.replayPolicy,
			)
			if !result.Outcome.Valid() {
				return rollbackSettlement{}, err
			}
			return rollbackSettlement{result: result, err: err}, nil
		},
		func(settlement rollbackSettlement) error {
			return l.applyRollbackSettlement(settlement)
		},
	)
}

func (l *sessionLifecycle) applyRollbackSettlement(settlement rollbackSettlement) error {
	result := settlement.result
	switch result.Outcome {
	case mutation.Rejected:
		l.root.message("rollback refused · " + errors.Join(result.Refusal, settlement.err).Error())
		return nil
	case mutation.Unknown:
		l.root.message(rollbackOutcomeNotice(settlement.err))
		return nil
	case mutation.Confirmed:
	default:
		return errors.New("rollback settlement returned an invalid outcome")
	}

	if settlement.err != nil {
		l.root.message("rollback committed. Local recovery is pending. " + settlement.err.Error())
		return nil
	}
	installation, err := l.prepareSessionInstallation(result.Snapshot)
	if err != nil {
		l.root.message("rollback committed. The Session could not be refreshed. " + err.Error())
		return nil
	}
	l.install(installation)
	recovery := installation.authoring.Rollback
	if recovery == nil {
		return errors.New("confirmed rollback did not produce local recovery state")
	}
	l.root.message(describeRollbackDraft("rolled back session", *recovery))
	return nil
}

func rollbackRecoveryNotice(recovery workbench.SessionRollbackRecovery) string {
	return describeRollbackDraft("recovered rollback input", recovery)
}

func rollbackOutcomeNotice(cause error) string {
	return "rollback outcome is unknown. The original command remains saved. " + cause.Error()
}

func describeRollbackDraft(action string, recovery workbench.SessionRollbackRecovery) string {
	label := fmt.Sprintf("%s · %d runs removed", action, recovery.DroppedCount)
	if recovery.Merged {
		label += " · restored opening text before the newer draft"
	}
	if recovery.OpeningImages > 0 {
		label += fmt.Sprintf(" · reattach %d inline images", recovery.OpeningImages)
	}
	return label
}

func parseRollbackArgument(sessionID, argument string) (conversation.RollbackTarget, error) {
	fields := strings.Fields(argument)
	if len(fields) == 0 || len(fields) > 2 {
		return conversation.RollbackTarget{}, errors.New("usage: /rollback <run-id|all> [history|files|both]")
	}
	boundary := fields[0]
	if isAllArgument(boundary) {
		boundary = ""
	}
	scope := protocol.RestoreHistory
	if len(fields) == 2 {
		scope = protocol.RestoreType(strings.ToLower(fields[1]))
	}
	return conversation.RollbackTarget{SessionID: sessionID, ToRunID: boundary, Scope: scope}, nil
}
