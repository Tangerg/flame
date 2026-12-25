package terminal

import (
	"cmp"
	"context"
	"errors"
	"slices"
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
		l.runSessionChange(wording{doing: "checking the rollback", do: "check the rollback"}, editSession, func(ctx context.Context) (rollbackSettlement, error) {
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
	boundary := cmp.Or(shortIdentity(request.ToRunID), "the start of the session")
	return l.reviewRollback("Go back to "+boundary+"?", request, request.Scope)
}

// reviewRollback offers each scope with the preview Runtime will check, so what
// people confirm is what they read.
func (l *sessionLifecycle) reviewRollback(question string, target conversation.RollbackTarget, scopes ...protocol.RollbackScope) error {
	type review struct {
		previews []session.RollbackPreview
		withheld error
	}
	if !l.tasks.announcing(l.status, "loading the rollback preview").session(sessionOutputOperation,
		func(ctx context.Context) (review, error) {
			var result review
			for _, scope := range scopes {
				target.Scope = scope
				preview, err := session.PreviewRollback(ctx, l.runtime, target)
				switch {
				case err == nil:
					result.previews = append(result.previews, preview)
				case len(scopes) == 1 || !target.RestoresFiles():
					return review{}, err
				default:
					result.withheld = err
				}
			}
			return result, nil
		},
		func(result review, err error) {
			if err != nil {
				warnFailed(l.status, "review the rollback", err)
				return
			}
			var actions []confirmAction
			var removes, restores bool
			for _, preview := range result.previews {
				removes = removes || !preview.Target().FilesOnly()
				restores = restores || preview.Target().RestoresFiles()
				actions = append(actions, confirmAction{rollbackLabel(preview), func() { l.rollbackSession(preview) }})
			}
			notes := []string{"This cannot be undone."}
			if removes {
				notes = append(notes, "The first removed prompt returns to your draft.")
			}
			if restores {
				notes = append(notes, "Ignored and oversized files are not archived. Content that conflicts with the archive stops the restore.")
			}
			switch {
			case errors.Is(result.withheld, protocol.ErrBoundaryInvalid):
				notes = append(notes, "Files cannot be restored. None were saved at that point.")
			case result.withheld != nil:
				notes = append(notes, "Files cannot be restored: "+result.withheld.Error())
			}
			l.confirm.chooseWhile(question, strings.Join(notes, "\n"), nil, actions)
		},
	) {
		return sessionOutputOperation.busy()
	}
	return nil
}

func rollbackLabel(preview session.RollbackPreview) string {
	if preview.Target().FilesOnly() {
		return "Only restore files"
	}
	label := "Remove " + countedNoun(preview.RemovedTurns(), "turn")
	if preview.Target().RestoresFiles() {
		label += " and restore files"
	}
	return label
}

func (a *app) newRollbackPicker() *pickerDialog[timelineEntry] {
	return newPickerDialog(pickerDialogConfig[timelineEntry]{
		stack: a.stack, title: "Go back to before", verb: always[timelineEntry]("choose"),
		pickerConfig: pickerConfig[timelineEntry]{
			placeholder: "search prompts",
			label:       func(entry timelineEntry) string { return entry.label(a.prompt.theme.Glyphs) },
			detail:      timelineEntry.detail,
			choose: func(entry timelineEntry) {
				target := conversation.RollbackTarget{SessionID: entry.Run.SessionID, ToRunID: entry.Previous}
				scopes := []protocol.RollbackScope{protocol.RollbackHistory}
				if a.runtime.SupportsFeature(protocol.FeatureCheckpoints) {
					scopes = append(scopes, protocol.RollbackHistoryAndFiles, protocol.RollbackFiles)
				}
				if err := a.lifecycle.reviewRollback("Go back to before “"+entry.label(a.prompt.theme.Glyphs)+"”?", target, scopes...); err != nil {
					a.status.warn(err.Error())
				}
			},
		},
	})
}

func (a *app) rollBack(argument string) error {
	if strings.TrimSpace(argument) != "" {
		return a.lifecycle.prepareSessionRollback(argument)
	}
	a.readTimeline(func(history timelineHistory) {
		entries := slices.DeleteFunc(buildTimelineEntries(history.runs, history.prompts), func(entry timelineEntry) bool { return entry.Depth > 0 })
		a.rollbacks.show(entries)
	})
	return nil
}

const rollBackSession = "roll back the session"

type rollbackSettlement struct {
	result session.RollbackResult
	err    error
}

func (l *sessionLifecycle) rollbackSession(preview session.RollbackPreview) {
	l.runSessionChange(wording{doing: "rolling back the session", do: rollBackSession}, editSession,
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
		warnFailed(l.status, rollBackSession, errors.Join(result.Refusal, settlement.err))
		return nil
	case mutation.Unknown:
		l.status.warn(rollbackOutcomeNotice(settlement.err))
		return nil
	case mutation.Confirmed:
	default:
		return errors.New("rollback settlement returned an invalid outcome")
	}

	if settlement.err != nil {
		l.warnOutdatedRollback(settlement.err)
		return nil
	}
	installation, err := l.prepareSessionInstallation(result.Snapshot)
	if err != nil {
		l.warnOutdatedRollback(err)
		return nil
	}
	l.install(installation)
	recovery := installation.authoring.Rollback
	if recovery == nil {
		return errors.New("confirmed rollback did not produce local recovery state")
	}
	l.status.tell(describeRollbackDraft("rolled back", *recovery))
	return nil
}

func (l *sessionLifecycle) warnOutdatedRollback(err error) {
	l.status.warn("rolled back the session, but could not update this page: " + err.Error())
}

func rollbackRecoveryNotice(recovery workbench.SessionRollbackRecovery) string {
	return describeRollbackDraft("recovered rollback input", recovery)
}

func rollbackOutcomeNotice(cause error) string {
	notice := "the rollback of this session is not confirmed, check it with /rollback retry"
	if cause != nil {
		notice += ": " + cause.Error()
	}
	return notice
}

func describeRollbackDraft(action string, recovery workbench.SessionRollbackRecovery) string {
	label := action + " · " + countedNoun(recovery.DroppedCount, "turn") + " removed"
	if recovery.Merged {
		label += " · restored opening text before the newer draft"
	}
	if recovery.Attachments > 0 {
		label += " · " + countedNoun(recovery.Attachments, "attachment") + " restored"
	}
	return label
}

func parseRollbackArgument(sessionID, argument string) (conversation.RollbackTarget, error) {
	fields := strings.Fields(argument)
	if len(fields) == 0 || len(fields) > 2 {
		return conversation.RollbackTarget{}, errCommandUsage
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
