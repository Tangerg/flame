package terminal

import (
	"context"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestTerminalSessionTransferFollowsItsInstalledView(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	trajectory := terminalActionInstallation(t, connection, "flame.trajectory")
	localDirectory := t.TempDir()
	config := sessionNavigationConfig(connection, source)
	config.LocalDirectory.Path = localDirectory
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")

	const original = "Accepted archive title"
	const changed = "Updated after export"
	invokeTerminalAction(t, host, "/rename "+original)
	host.Shows(t, "Flame  "+original)
	invokeTerminalAction(t, host, "/export archive original.json")
	host.Shows(t, "exported the session to")
	data, err := os.ReadFile(filepath.Join(localDirectory, "original.json"))
	if err != nil {
		t.Fatal(err)
	}
	var archive protocol.Archive
	if err := json.Unmarshal(data, &archive); err != nil {
		t.Fatal(err)
	}
	if archive.Session.ID != source.ID || archive.Session.Title != original {
		t.Fatalf("archive contains Session %s %q", archive.Session.ID, archive.Session.Title)
	}
	invokeTerminalAction(t, host, "/rename "+changed)
	host.Shows(t, "Flame  "+changed)

	invokeTerminalAction(t, host, "/import original.json")
	host.Shows(t, "Replace the session")
	disabled, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: trajectory.ID, Release: trajectory.Selected.Digest}, Version: trajectory.Version, Enabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	host.Hides(t, "Replace the session")
	invokeTerminalAction(t, host, "/export archive withdrawn.json")
	host.Shows(t, "unknown command: /export")
	if _, err := os.Stat(filepath.Join(localDirectory, "withdrawn.json")); !os.IsNotExist(err) {
		t.Fatalf("withdrawn export created a file: %v", err)
	}
	snapshot, err := connection.GetSession(t.Context(), source.ID)
	if err != nil || snapshot.Info.Title != changed {
		t.Fatalf("withdrawn import altered the Session: %q, %v", snapshot.Info.Title, err)
	}

	host.Press(input.Esc)
	host.Press(input.Esc)
	if _, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: trajectory.ID, Release: trajectory.Selected.Digest}, Version: disabled.Version, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !host.Type("/import") {
		t.Fatal("terminal refused the import prefix")
	}
	host.Shows(t, "Import and open a portable JSON session")
	if !host.Type(" original.json") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the restored import command")
	}
	host.Shows(t, "Replace the session")
	if !host.Press(input.Down) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the import confirmation")
	}
	host.Shows(t, "imported the session · "+original)
	snapshot, err = connection.GetSession(t.Context(), source.ID)
	if err != nil || snapshot.Info.Title != original {
		t.Fatalf("confirmed import did not restore the original archive: %q, %v", snapshot.Info.Title, err)
	}
}

func TestTerminalFeedbackKeepsTheFinishedReplyAndExactProvider(t *testing.T) {
	provider, entered, finishModel := openSteeringModel(t)
	connection, source := openTerminalIntegrationRuntime(t, provider)
	feedback := terminalActionInstallation(t, connection, "flame.feedback")
	// Observe the one-line command acknowledgement before subscribing to
	// background refreshes that can replace it.
	notifications := make(chan struct{})
	config := sessionNavigationConfig(delayedSessionNotifications{connection, notifications}, source)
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
	host.Shows(t, "tab read")
	snapshot, err := connection.GetSession(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, active := snapshot.ActiveRun(); active {
		t.Fatal("terminal offered to send before its Run settled")
	}
	transcript := snapshot.Transcript()
	index := slices.IndexFunc(transcript, func(block conversation.Block) bool {
		return block.Kind == conversation.BlockAssistant && block.Text == replyText
	})
	if index < 0 {
		t.Fatal("finished reply is missing from the Session")
	}
	reply := transcript[index]
	const note = "The terminal vote kept its original reply"
	invokeTerminalAction(t, host, `/feedback {"rating":"positive","text":"`+note+`"}`)
	host.Shows(t, "recorded the feedback")
	close(notifications)

	request, err := json.Marshal(protocol.ListTrajectoryRequest{SessionKey: protocol.SessionKey{SessionID: source.ID, HistoryID: source.HistoryID}, ItemID: reply.ID, Kind: "item"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := connection.QueryJSON(ctx, "trajectory.list", request)
	if err != nil {
		t.Fatal(err)
	}
	var result protocol.Page[protocol.Trace]
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 || result.Data[0].RunID != reply.RunID || result.Data[0].ItemID != reply.ID {
		t.Fatalf("unexpected trace: %+v", result)
	}
	notes := result.Data[0].Annotations
	if len(notes) != 1 {
		t.Fatalf("annotations = %+v, want one", notes)
	}
	vote := notes[0]
	contribution := feedback.Release.TerminalViews[0].ContributionID
	if vote.SessionID != source.ID || vote.Target.ID != reply.ID || vote.Source.InstallationID != feedback.ID || vote.Source.Release != feedback.Selected.Digest || vote.Source.ContributionID != contribution {
		t.Fatalf("feedback attached to the wrong source or item: %+v", vote)
	}
	var signal map[string]string
	if err := json.Unmarshal(vote.Payload, &signal); err != nil || signal["text"] != note || signal["rating"] != "positive" {
		t.Fatalf("invalid annotation: %+v, %v", signal, err)
	}
}

func terminalActionInstallation(t *testing.T, connection *runtimebinding.Connection, name string) pluginview.Package {
	t.Helper()
	installations, err := pluginview.Packages(t.Context(), connection)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(installations, func(installation pluginview.Package) bool {
		return installation.Selected.Name == name && installation.Presentation == protocol.PluginPresentationAdmitted
	})
	if index < 0 || len(installations[index].Release.TerminalViews) == 0 {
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

type heldPluginReply struct {
	Runtime
	committed chan<- error
	release   <-chan struct{}
}

func (h heldPluginReply) SubmitPluginCall(ctx context.Context, slot string, request protocol.CallPluginRequest) error {
	err := h.Runtime.SubmitPluginCall(ctx, slot, request)
	select {
	case h.committed <- err:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	select {
	case <-h.release:
		return err
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func TestTerminalScheduleRetainsItsWorkspaceUntilTheFolderIsEdited(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	catalog, err := pluginview.ReadViews(t.Context(), connection)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(catalog.Views, func(view pluginview.View) bool { return view.ID == "schedules" })
	if at < 0 {
		t.Fatalf("missing schedules view: %v", catalog.Problems)
	}
	view := catalog.Views[at]
	request, err := view.Request(view.List.Method, []byte(`{"limit":10}`))
	if err != nil {
		t.Fatal(err)
	}
	committed := make(chan error, 1)
	release := make(chan struct{})
	host := openSessionNavigationTerminal(t, heldPluginReply{Runtime: connection, committed: committed, release: release}, source)
	create, ok := view.Action("create")
	if !ok {
		t.Fatal("missing schedule creation")
	}
	edit, ok := view.Action("edit")
	if !ok {
		t.Fatal("missing schedule editing")
	}
	revision := func(previous pluginview.Row) pluginview.Row {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		select {
		case err := <-committed:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("schedule command did not finish", context.Cause(ctx))
		}
		result, err := connection.QueryPlugin(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		page, err := view.Page(result.Output)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Rows) != 1 {
			t.Fatalf("expected one schedule, got %v", page.Rows)
		}
		row := page.Rows[0]
		if row.Text("/revision") == previous.Text("/revision") {
			t.Fatalf("unchanged schedule: %v", row)
		}
		return row
	}
	invokeTerminalAction(t, host, "/schedules create")
	fillScheduleForm(t, host, create, func(field string) {
		if field == "/instructions" {
			host.Type("Check the project")
		}
	})
	item := revision(nil)
	original := source.Workspace
	if id := item.Text("/workspaceId"); id != original.ID {
		t.Fatalf("created in %q, want %s", id, original.ID)
	}
	// The schedule exists while the terminal is still waiting for the reply.
	for _, command := range []string{"/schedules create", "/plugins check cmd_pending"} {
		invokeTerminalAction(t, host, command)
		host.Shows(t, "wait for the current plugin action to finish")
		host.Shows(t, command)
		if !host.Send(input.Key{Code: input.Character, Rune: 'u', Mods: input.Ctrl}) {
			t.Fatal("could not clear the command")
		}
	}
	command := "/schedules edit " + item.Text("/id")
	invokeTerminalAction(t, host, command)
	host.Shows(t, "wait for the current plugin action to finish")
	host.Shows(t, command)
	close(release)
	host.Shows(t, strings.ToLower(create.Title)+" done")
	if err := os.Rename(original.Path, filepath.Join(t.TempDir(), "original")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(original.Path, 0700); err != nil {
		t.Fatal(err)
	}
	replacement, err := connection.Resolve(t.Context(), original.Path)
	if err != nil || replacement.ID == original.ID {
		t.Fatalf("replacement: %v, %v", replacement, err)
	}

	if !host.Press(input.Enter) {
		t.Fatal("terminal refused the retained edit")
	}
	fillScheduleForm(t, host, edit, func(field string) {
		if field == "/title" {
			host.Type("Renamed")
		}
	})
	host.Shows(t, strings.ToLower(edit.Title)+" done")
	row := revision(item)
	if row.Text("/title") != "Renamed" || row.Text("/workspaceId") != original.ID {
		t.Fatalf("title edit saved %q in workspace %q, want Renamed in %q", row.Text("/title"), row.Text("/workspaceId"), original.ID)
	}
	invokeTerminalAction(t, host, command)
	fillScheduleForm(t, host, edit, func(field string) {
		if field == "/locator" {
			if !host.Press(input.End) || !host.Type("x") || !host.Press(input.Backspace) {
				t.Fatal("could not re-enter the original folder")
			}
		}
	})
	row = revision(row)
	if id := row.Text("/workspaceId"); id != replacement.ID {
		t.Fatalf("reselected folder kept %q, want %s", id, replacement.ID)
	}
}

func fillScheduleForm(t *testing.T, host *uitest.Host, action protocol.PluginTerminalAction, edit func(string)) {
	t.Helper()
	host.Shows(t, action.Title)
	first := true
	for _, item := range action.Input {
		if item.Value.Form == nil {
			continue
		}
		if !first && !host.Press(input.Tab) {
			t.Fatal("could not focus", item.Path)
		}
		first = false
		edit(item.Path)
	}
	if !host.Press(input.Enter) {
		t.Fatal("could not submit", action.Title)
	}
}
