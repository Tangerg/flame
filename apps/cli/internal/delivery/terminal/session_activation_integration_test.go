package terminal

import (
	"context"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestFailedSessionActivationKeepsDraftsAndTheOriginalRollbackReceipt(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	destination, err := connection.CreateSession(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const title = "Activation target"
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: destination.ID, Version: destination.Version, Title: new(title),
	}); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	store, err := openTestWorkbench(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	const baseline = "source draft"
	const edit = " with later changes"
	const destinationDraft = "destination draft"
	if err := store.SaveDraft(source.ID, workbench.Draft{Message: authoring.Message{Text: baseline}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDraft(destination.ID, workbench.Draft{Message: authoring.Message{Text: destinationDraft}}); err != nil {
		t.Fatal(err)
	}
	request, err := connection.ReviewRollback(ctx, conversation.RollbackTarget{SessionID: destination.ID, Scope: protocol.RollbackHistory})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Rollback(ctx, connection, store, connection.NewCommand(), request); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	captured := make(chan context.Context, 1)
	release := make(chan struct{})
	backend := &heldSessionActivation{
		Connection: connection, destinationID: destination.ID,
		read: heldSessionRead{captured: captured, release: release},
	}
	config := sessionNavigationConfig(backend, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, stop, currentStore := runUIFromConfig(t, config)
	defer stop()
	host.Shows(t, baseline)
	database := inspectSessionWorkbench(t, directory)
	if _, err := database.ExecContext(ctx, `CREATE TRIGGER refuse_rollback_consumption
		BEFORE DELETE ON restorations
		BEGIN SELECT RAISE(ABORT, 'rollback receipt consumption refused'); END`); err != nil {
		t.Fatal(err)
	}
	if !host.Send(input.Key{Code: input.Character, Rune: 'r', Mods: input.Ctrl}) {
		t.Fatal("terminal refused to open Sessions")
	}
	host.Shows(t, "search sessions")
	openSessionByTitle(t, host, title)
	awaitSessionRead(t, ctx, captured, "destination snapshot")
	if !host.Press(input.End) || !host.Type(edit) {
		t.Fatal("terminal refused edits during navigation")
	}
	host.Shows(t, baseline+edit)
	close(release)
	host.Shows(t, "could not open the session")
	assertUnchanged := func(store *workbench.Store) {
		t.Helper()
		if draft, _ := store.Draft(source.ID); draft.Text != baseline+edit {
			t.Fatalf("failed activation changed the source draft to %q", draft.Text)
		}
		if draft, _ := store.Draft(destination.ID); draft.Text != destinationDraft {
			t.Fatalf("failed activation changed the destination draft to %q", draft.Text)
		}
		if workspaces := store.Workspaces(); len(workspaces) != 1 || workspaces[0].Path != source.Workspace.Path {
			t.Fatalf("failed activation changed recent workspaces: %+v", workspaces)
		}
	}
	assertUnchanged(currentStore())
	stop()
	if _, err := database.ExecContext(ctx, "DROP TRIGGER refuse_rollback_consumption"); err != nil {
		t.Fatal(err)
	}
	reopened, err := openTestWorkbench(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	assertUnchanged(reopened)
	activated, err := reopened.ActivateSession(workbench.SessionActivation{SessionID: destination.ID, WorkspacePath: destination.Workspace.Path})
	if err != nil || activated.Rollback == nil || activated.Draft.Text != destinationDraft {
		t.Fatalf("the next activation = %+v, %v, want the result of the rollback", activated, err)
	}
}

type heldSessionActivation struct {
	*runtimebinding.Connection
	destinationID string
	read          heldSessionRead
}

func (r *heldSessionActivation) GetSession(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	snapshot, err := r.Connection.GetSession(ctx, id)
	if err == nil && id == r.destinationID {
		return r.read.wait(ctx, snapshot)
	}
	return snapshot, err
}
