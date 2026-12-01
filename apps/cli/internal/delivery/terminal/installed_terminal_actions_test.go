package terminal

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestTerminalSessionTransferFollowsItsInstalledView(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	trajectory := terminalActionInstallation(t, connection, "flame.trajectory")
	localDirectory := t.TempDir()
	config := sessionNavigationConfig(connection, connection, source)
	config.LocalDirectory = localDirectory
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")

	const original = "Accepted archive title"
	const changed = "Updated after export"
	invokeTerminalAction(t, host, "/rename "+original)
	host.Shows(t, "renamed session to "+original)
	invokeTerminalAction(t, host, "/export json original.json")
	host.Shows(t, "exported session")
	data, err := os.ReadFile(filepath.Join(localDirectory, "original.json"))
	if err != nil {
		t.Fatal(err)
	}
	var archive protocol.SessionArtifact
	if _, err := protocol.DecodeRequest(data, &archive); err != nil {
		t.Fatal(err)
	}
	if archive.Session.ID != source.ID || archive.Session.Title != original {
		t.Fatalf("archive contains Session %s %q", archive.Session.ID, archive.Session.Title)
	}
	invokeTerminalAction(t, host, "/rename "+changed)
	host.Shows(t, "renamed session to "+changed)

	invokeTerminalAction(t, host, "/import original.json")
	host.Shows(t, "Import and replace")
	if _, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
		InstallationID: trajectory.ID, Enabled: false,
	}, ""); err != nil {
		t.Fatal(err)
	}
	host.Hides(t, "Import and replace")
	invokeTerminalAction(t, host, "/export json withdrawn.json")
	host.Shows(t, "unknown command: /export")
	if _, err := os.Stat(filepath.Join(localDirectory, "withdrawn.json")); !os.IsNotExist(err) {
		t.Fatalf("withdrawn export created a file: %v", err)
	}
	snapshot, err := connection.GetSession(t.Context(), source.ID)
	if err != nil || snapshot.Session.Title != changed {
		t.Fatalf("withdrawn import altered the Session: %q, %v", snapshot.Session.Title, err)
	}

	host.Press(input.Esc)
	host.Press(input.Esc)
	if _, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
		InstallationID: trajectory.ID, Enabled: true,
	}, ""); err != nil {
		t.Fatal(err)
	}
	if !host.Type("/import") {
		t.Fatal("terminal refused the import prefix")
	}
	host.Shows(t, "Import and open a portable JSON session")
	if !host.Type(" original.json") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the restored import command")
	}
	host.Shows(t, "Import and replace")
	if !host.Press(input.Down) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the import confirmation")
	}
	host.Shows(t, "session · "+original)
	snapshot, err = connection.GetSession(t.Context(), source.ID)
	if err != nil || snapshot.Session.Title != original {
		t.Fatalf("confirmed import did not restore the original archive: %q, %v", snapshot.Session.Title, err)
	}
}

func TestTerminalFeedbackKeepsTheFinishedReplyAndExactProvider(t *testing.T) {
	provider, entered, finishModel := openSteeringModel(t)
	connection, source := openTerminalIntegrationRuntime(t, provider)
	feedback := terminalActionInstallation(t, connection, "flame.feedback")
	// Observe the one-line command acknowledgement before subscribing to
	// background refreshes that can replace it.
	notifications := make(chan struct{})
	config := sessionNavigationConfig(connection, connection, source)
	config.Changes = delayedSessionNotifications{connection, notifications}
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")
	invokeTerminalAction(t, host, `/feedback {"rating":"positive"}`)
	host.Shows(t, "there is no finished assistant response for feedback")

	invokeTerminalAction(t, host, "A prompt with a finished reply")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("Runtime did not enter the loopback provider", context.Cause(ctx))
	}
	const replyText = "holding the first model call"
	host.Shows(t, replyText)
	finishModel()
	host.Shows(t, "enter send")
	snapshot, err := connection.GetSession(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, active := snapshot.ActiveRun(); active {
		t.Fatal("terminal offered to send before its Run settled")
	}
	index := slices.IndexFunc(snapshot.Transcript, func(block conversation.Block) bool {
		return block.Kind == conversation.BlockAssistant && block.Text == replyText
	})
	if index < 0 {
		t.Fatal("finished reply is missing from the Session")
	}
	reply := snapshot.Transcript[index]
	const note = "The terminal vote kept its original reply"
	invokeTerminalAction(t, host, `/feedback {"rating":"positive","text":"`+note+`"}`)
	host.Shows(t, "feedback recorded")
	close(notifications)

	request, err := json.Marshal(protocol.ExportTrajectoryRequest{SessionID: source.ID})
	if err != nil {
		t.Fatal(err)
	}
	var result protocol.ExportTrajectoryResponse
	host.Until(t, "the original Session to be idle for export", func() bool {
		data, err := connection.QueryJSON(ctx, "sessions.exportTrajectory", request)
		if errors.Is(err, conversation.ErrSessionBusy) {
			return false
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		return true
	})
	notes := result.Trajectory.Annotations
	if len(notes) != 1 {
		t.Fatalf("expected one annotation, got %+v", notes)
	}
	vote := notes[0]
	contribution := feedback.Selected.TerminalViews[0].Contribution
	expected := extension.ContributionSource{InstallationID: feedback.ID, Release: feedback.Selected.Digest, Contribution: contribution}
	if vote.SessionID != source.ID || vote.RunID != reply.RunID || vote.ItemID != reply.ID || vote.Source.ContributionSource != expected {
		t.Fatalf("feedback attached to the wrong source or item: %+v", vote)
	}
	var signal map[string]string
	if err := json.Unmarshal(vote.Content, &signal); err != nil || signal["text"] != note || signal["rating"] != "positive" {
		t.Fatalf("invalid annotation: %+v, %v", signal, err)
	}
}

func terminalActionInstallation(t *testing.T, connection *runtimebinding.Connection, name string) protocol.PluginInstallation {
	t.Helper()
	installations, err := connection.ListPlugins(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(installations, func(installation protocol.PluginInstallation) bool {
		return installation.Selected.Name == name && installation.Presentation == protocol.PluginPresentationAdmitted
	})
	if index < 0 || len(installations[index].Selected.TerminalViews) == 0 {
		t.Fatalf("the distribution did not admit terminal views for %s", name)
	}
	return installations[index]
}

func invokeTerminalAction(t *testing.T, host *uitest.Host, command string) {
	t.Helper()
	if !host.Type(command) || !host.Press(input.Enter) {
		t.Fatalf("terminal refused %q", command)
	}
}
