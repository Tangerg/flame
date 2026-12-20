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
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (l *sessionLifecycle) prepareSessionRollback(argument string) error {
	if strings.TrimSpace(argument) == "retry" {
		pending, ok := l.workbench.PendingSessionRollback(l.state.current.ID)
		if !ok || pending.Restoration != nil {
			return errors.New("no unconfirmed rollback for this session")
		}
		l.runSessionChange("retrying the original rollback", editSession, func(ctx context.Context) (rollbackSettlement, error) {
			result, err := session.RecoverRollback(ctx, l.runtime, l.workbench, pending, l.replayPolicy)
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
		func(ctx context.Context) (session.RollbackPreview, error) {
			return session.PreviewRollback(ctx, l.runtime, request)
		},
		func(preview session.RollbackPreview, err error) {
			if err != nil {
				l.root.message("preview rollback failed: " + err.Error())
				return
			}
			l.confirm.ask(
				"Rollback session",
				describeRollback(preview)+" This cannot be undone.",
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

func describeRollback(preview session.RollbackPreview) string {
	target := preview.Target()
	boundary := "the empty-session boundary"
	if target.ToRunID != "" {
		boundary = shortIdentity(target.ToRunID)
	}
	if target.FilesOnly() {
		return fmt.Sprintf("Restore checkpointed files to %s while keeping chat history? Ignored and oversized files are not archived; conflicting unarchived content blocks restore.", boundary)
	}
	removal := fmt.Sprintf("%d later root runs and their descendants", preview.LaterRootCount())
	if preview.LaterRootCount() == 1 {
		removal = "1 later root run and its descendants"
	}
	if target.RestoresFiles() {
		return fmt.Sprintf("Restore checkpointed files to %s, then remove %s? Ignored and oversized files are not archived; conflicting unarchived content blocks restore. Partial failures retain recovery intent.", boundary, removal)
	}
	return fmt.Sprintf("Restore %s to %s and remove %s?", target.Scope, boundary, removal)
}

type rollbackSettlement struct {
	result session.RollbackResult
	err    error
}

func (l *sessionLifecycle) rollbackSession(preview session.RollbackPreview) {
	l.runSessionChange("rolling back session", editSession,
		func(ctx context.Context) (rollbackSettlement, error) {
			result, err := session.Rollback(
				ctx, l.runtime, l.workbench, preview,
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
	if recovery.Attachments > 0 {
		label += fmt.Sprintf(" · %d attachments restored", recovery.Attachments)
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
	scope := protocol.RollbackHistory
	if len(fields) == 2 {
		switch strings.ToLower(fields[1]) {
		case "history":
		case "files":
			scope = protocol.RollbackFiles
		case "both":
			scope = protocol.RollbackHistoryAndFiles
		default:
			return conversation.RollbackTarget{}, errors.New("rollback scope must be history, files or both")
		}
	}
	return conversation.RollbackTarget{SessionID: sessionID, ToRunID: boundary, Scope: scope}, nil
}
