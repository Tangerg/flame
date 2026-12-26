package terminal

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/sessionartifact"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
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
	started := l.tasks.announcing(l.status, "checking the session archive").session(sessionOutputOperation,
		func(ctx context.Context) (session.ImportChoices, error) {
			artifact, err := sessionartifact.Store{}.Load(ctx, workspace, path)
			if err != nil {
				return session.ImportChoices{}, err
			}
			return l.runtime.PreviewImport(ctx, artifact, workspaceID)
		},
		func(prepared session.ImportChoices, err error) {
			if err != nil {
				warnFailed(l.status, "import "+path, err)
				return
			}
			if !admitted() {
				l.status.warn("not imported, its plugin view is gone")
				return
			}
			current := prepared.Current
			title := displayTitle(conversation.Session{ID: current.SessionID, Title: prepared.Title})
			detail := title + "\n" + countedNoun(prepared.Turns, "turn") + format.Separator + "exported " + format.Ago(prepared.ExportedAt)
			var actions []confirmAction
			for _, original := range prepared.Originals {
				actions = append(actions, confirmAction{"Check the earlier import", func() { l.importSession(original) }})
			}
			if len(actions) > 0 {
				detail += "\n\nAn earlier import of this file is not confirmed."
			}
			switch {
			case prepared.Refusal != nil:
				detail += "\n\nIt cannot be imported again: " + prepared.Refusal.Error() + "."
			case current.Existing != nil:
				detail += "\n\nYou already have this session. The exported one replaces it."
				actions = append(actions, confirmAction{"Replace the session", func() { l.importSession(current) }})
			default:
				actions = append(actions, confirmAction{"Import", func() { l.importSession(current) }})
			}
			l.confirm.chooseWhile("Import "+filepath.Base(path)+"?", detail, admitted, actions)
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}

const (
	importSession = "import the session"
	exportSession = "export the session"
)

func (l *sessionLifecycle) importSession(selection journal.RestoreSelection) {
	text := wording{doing: "importing the session", done: "imported the session", do: importSession}
	l.runSessionMutation(sessionChangeText{wording: text}, readCommittedSession, func(ctx context.Context) (conversation.Session, error) {
		return l.runtime.ImportSession(ctx, selection)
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
				warnFailed(l.status, exportSession, err)
				return
			}
			if !admitted() {
				l.status.warn("not exported, its plugin view is gone")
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
			tellPublication(l.status, result)
		},
	)
	if !started {
		l.status.warn(sessionOutputOperation.busy().Error())
	}
}

func tellPublication(to notices, result sessionartifact.Publication) {
	exported := "exported the session to " + result.Path
	switch {
	case !result.Committed():
		warnFailed(to, exportSession, result.Err)
	case result.State == sessionartifact.Visible:
		to.warn(exported + ", but the disk may not keep it: " + result.Err.Error())
	case result.Err != nil:
		to.warn(exported + ", but could not clean up: " + result.Err.Error())
	default:
		to.tell(exported)
	}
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
