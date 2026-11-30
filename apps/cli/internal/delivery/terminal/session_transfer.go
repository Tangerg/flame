package terminal

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/sessionartifact"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/packages/go-sdk/filesystem/commit"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func availableWithSessionTransfer(a *app) extensions.CommandAvailability {
	if unavailable := availableWithoutActiveRun(a); !unavailable.Enabled() {
		return unavailable
	}
	return availableWithRuntimeFeature(a, protocol.FeatureSessionExport)
}

type sessionImport struct {
	path     string
	artifact session.Document
}

func (l *sessionLifecycle) prepareSessionImport(path string, admitted func() bool) error {
	workspace := authoringDirectory(l.localDirectory, l.state.current.Workspace.Path)
	l.root.message("reading session artifact")
	started := l.tasks.session(sessionOutputOperation,
		func(context.Context) (sessionImport, error) {
			artifact, err := sessionartifact.Store{}.Load(workspace, path)
			return sessionImport{path: path, artifact: artifact}, err
		},
		func(prepared sessionImport, err error) {
			if err != nil {
				l.root.message("import session failed: " + err.Error())
				return
			}
			if !admitted() {
				l.root.message("import canceled because its plugin view was withdrawn")
				return
			}
			l.confirm.askWhile(
				"Import session",
				"Import "+prepared.path+"? An existing session with the artifact ID will be replaced.",
				"Import and replace",
				"",
				admitted,
				func() { l.importSession(prepared.artifact) },
			)
		},
	)
	if !started {
		return sessionOutputOperation.busy()
	}
	return nil
}

func (l *sessionLifecycle) importSession(artifact session.Document) {
	text := sessionChangeText{working: "importing session", committed: "imported session"}
	l.runSessionMutation(text, readCommittedSession, func(ctx context.Context) (sessionMutationResult, error) {
		imported, err := l.transfers.ImportSession(ctx, session.ImportRequest{Artifact: artifact})
		return sessionMutationResult{session: imported}, err
	})
}

func (l *sessionLifecycle) exportSession(argument string, admitted func() bool) error {
	format, filename, err := parseExportArgument(argument)
	if err != nil {
		return err
	}
	sessionID := l.state.current.ID
	workspace := authoringDirectory(l.localDirectory, l.state.current.Workspace.Path)
	title := l.state.current.Title
	started := l.tasks.application(sessionOutputOperation,
		func(ctx context.Context) (session.Document, error) {
			return l.transfers.ExportSession(ctx, session.ExportRequest{SessionID: sessionID, Format: format})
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
	if result.State == commit.Visible {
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
