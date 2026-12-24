package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/sessionartifact"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func availableWithSessionTransfer(a *app) extensions.CommandAvailability {
	if unavailable := availableWithoutActiveRun(a); !unavailable.Enabled() {
		return unavailable
	}
	return availableWithRuntimeFeature(a, protocol.FeatureSessionExport)
}

func (l *sessionLifecycle) prepareSessionImport(path string, admitted func() bool) error {
	workspace := authoringDirectory(l.localDirectory, l.state.current.Workspace.Path)
	workspaceID := l.state.current.Workspace.ID
	l.root.message("checking session archive")
	started := l.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (session.ImportChoices, error) {
			artifact, err := sessionartifact.Store{}.Load(workspace, path)
			if err != nil {
				return session.ImportChoices{}, err
			}
			return l.runtime.PreviewImport(ctx, artifact, workspaceID)
		},
		func(prepared session.ImportChoices, err error) {
			if err != nil {
				l.root.message("import session failed: " + err.Error())
				return
			}
			if !admitted() {
				l.root.message("import canceled because its plugin view was withdrawn")
				return
			}
			current := prepared.Current
			detail := fmt.Sprintf("Session %s in workspace %s from %s. %d runs, %d items, %d unresolved effects.", current.SessionID, current.WorkspaceID, path, prepared.Roots, prepared.Items, prepared.Unresolved)
			var actions []confirmAction
			for _, original := range prepared.Originals {
				target := "create"
				if original.Existing != nil {
					target = "replace history " + original.Existing.HistoryID
				}
				actions = append(actions, confirmAction{"Recover original import " + string(original.Original) + " (" + target + ")", func() { l.importSession(original) }})
			}
			if len(prepared.BlockedBy) > 0 {
				detail += " New import blocked by " + strings.Join(prepared.BlockedBy, ", ")
			} else {
				action := "Import"
				if current.Existing != nil {
					action = "Import and replace history " + current.Existing.HistoryID
				}
				actions = append(actions, confirmAction{action, func() { l.importSession(current) }})
			}
			l.confirm.chooseWhile("Import this session?", detail, admitted, actions)
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}

func (l *sessionLifecycle) importSession(preview session.ImportReview) {
	text := sessionChangeText{working: "importing session", committed: "imported session"}
	l.runSessionMutation(text, readCommittedSession, func(ctx context.Context) (sessionMutationResult, error) {
		imported, err := l.runtime.ImportSession(ctx, preview)
		return sessionMutationResult{session: imported}, err
	})
}

func (l *sessionLifecycle) exportSession(argument string, admitted func() bool) error {
	format, filename, err := parseExportArgument(argument)
	if err != nil {
		return err
	}
	key := protocol.SessionKey{SessionID: l.state.current.ID, HistoryID: l.state.current.HistoryID}
	workspace := authoringDirectory(l.localDirectory, l.state.current.Workspace.Path)
	title := l.state.current.Title
	started := l.tasks.application(sessionOutputOperation,
		func(ctx context.Context) (session.Document, error) {
			return l.runtime.ExportSession(ctx, protocol.ExportHistoryRequest{SessionKey: key, Format: format})
		},
		func(document session.Document, err error) {
			if err != nil {
				l.root.message("export session failed: " + err.Error())
				return
			}
			if !admitted() {
				l.root.message("export canceled because its plugin view was withdrawn")
				return
			}
			l.publishSession(workspace, title, filename, document)
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}

func (l *sessionLifecycle) publishSession(workspace, title, filename string, document session.Document) {
	started := l.tasks.application(sessionOutputOperation,
		func(context.Context) (sessionartifact.Publication, error) {
			return sessionartifact.Store{}.Publish(workspace, title, filename, document), nil
		},
		func(result sessionartifact.Publication, _ error) {
			l.root.message(sessionPublicationMessage(result))
		},
	)
	if !started {
		l.root.message(sessionOutputOperation.busy().Error())
	}
}

func sessionPublicationMessage(result sessionartifact.Publication) string {
	if !result.Committed() {
		return "export session failed: " + result.Err.Error()
	}
	message := "exported session · " + result.Path
	if result.State == sessionartifact.Visible {
		return message + " · durability unconfirmed: " + result.Err.Error()
	}
	if result.Err != nil {
		return message + " · cleanup failed: " + result.Err.Error()
	}
	return message
}

func parseExportArgument(argument string) (protocol.ExportFormat, string, error) {
	argument = strings.TrimSpace(argument)
	formatName, filename, found := strings.Cut(argument, " ")
	if !found {
		formatName, filename = argument, ""
	}
	format, err := session.ParseDocumentFormat(formatName)
	if err != nil {
		return "", "", err
	}
	return format, strings.TrimSpace(filename), nil
}
