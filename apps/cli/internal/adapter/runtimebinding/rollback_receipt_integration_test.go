package runtimebinding

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sessionworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type interruptedRollbackReply struct {
	*Connection
	disconnect context.CancelFunc
}

func (r interruptedRollbackReply) RollbackSession(ctx context.Context, request conversation.RollbackSession, mode mutation.Delivery) (conversation.RollbackRestoration, error) {
	if _, err := r.Connection.RollbackSession(ctx, request, mode); err != nil {
		return conversation.RollbackRestoration{}, err
	}
	r.disconnect()
	return conversation.RollbackRestoration{}, conversation.ErrDisconnected
}

func configureRecordingModel(t *testing.T) {
	t.Helper()
	configureIntegrationRuntime(t)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Stream bool `json:"stream"`
		}
		if err := json.UnmarshalRead(r.Body, &request); err != nil {
			http.Error(w, "invalid model request", http.StatusBadRequest)
			return
		}
		if err := writeColdTailCompletion(w, request.Stream, "Recorded.", nil); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", coldTailModel)
	t.Setenv("FLAME_BASEURL", provider.URL)
}

func TestRollbackRecoveryUsesTheOriginalReceiptAfterMoreRuns(t *testing.T) {
	configureRecordingModel(t)
	workspace := t.TempDir()
	connection := openIntegrationRuntime(t, workspace)
	ctx := t.Context()
	created, err := connection.CreateSession(ctx, workspace)
	if err != nil {
		t.Fatal(err)
	}
	title := "Rollback receipt"
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{SessionID: created.ID, Version: created.Version, Title: &title}); err != nil {
		t.Fatal(err)
	}
	startRun := func(prompt string) string {
		t.Helper()
		stream, err := connection.StartRun(ctx, testStartRequest(t, connection, created.ID, prompt))
		if err != nil {
			t.Fatal(err)
		}
		awaitRunBoundary(t, ctx, connection, created.ID, stream.RunID)
		return stream.RunID
	}
	kept := startRun("Keep this prompt.")
	const droppedInput = "Recover this prompt from the original receipt."
	dropped := startRun(droppedInput)
	before, err := connection.GetSession(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := sessionworkflow.PreviewRollback(ctx, connection, conversation.RollbackTarget{
		SessionID: created.ID, ToRunID: kept, Scope: protocol.RollbackHistory,
	})
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	policy, err := mutation.NewReplayPolicy(connection.Discovery().ServerCapabilities, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store := openTestWorkbench(t, directory)
	call, disconnect := context.WithCancel(ctx)
	defer disconnect()
	interrupted := interruptedRollbackReply{Connection: connection, disconnect: disconnect}
	newerDraft := droppedInput + strings.Repeat("n", authoring.MaxMessageTextBytes-len(droppedInput))
	if err := store.SaveDraft(created.ID, workbench.Draft{Message: authoring.Message{Text: newerDraft}}); err != nil {
		t.Fatal(err)
	}
	_, err = sessionworkflow.Rollback(call, interrupted, store, preview, policy)
	if !errors.Is(err, context.Canceled) && !errors.Is(err, conversation.ErrDisconnected) {
		t.Fatalf("interrupted rollback = %v; want a lost reply", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	committed, err := connection.GetSession(ctx, created.ID)
	if err != nil || len(committed.Runs) != 1 || committed.Runs[0].ID != kept ||
		committed.Session.HistoryID == before.Session.HistoryID || committed.Session.Version == before.Session.Version || committed.Session.ID != before.Session.ID || committed.Session.Title != before.Session.Title {
		t.Fatalf("committed rollback = %+v, %v; want original surviving run and a fresh history version", committed.Runs, err)
	}
	later := startRun("This later prompt must survive recovery.")
	reopened := openTestWorkbench(t, directory)
	pending, ok := reopened.PendingSessionRollback(created.ID)
	if !ok {
		t.Fatal("lost the original rollback request")
	}
	if _, err := sessionworkflow.RecoverRollback(ctx, connection, reopened, pending, policy); err != nil {
		t.Fatal(err)
	}
	activation := workbench.SessionActivation{SessionID: created.ID, WorkspacePath: committed.Session.Workspace.Path}
	restored, err := reopened.ActivateSession(activation)
	wantDraft := droppedInput + "\n\n" + newerDraft
	if err != nil || restored.Rollback == nil || restored.Rollback.DroppedCount != 1 || !restored.Rollback.Merged || restored.Draft.Text != wantDraft {
		t.Fatalf("recovered %d draft bytes, receipt %+v, error %v; want original input of Run %q before the newer draft", len(restored.Draft.Text), restored.Rollback, err, dropped)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	restarted := openTestWorkbench(t, directory)
	repeated, err := restarted.ActivateSession(activation)
	if err != nil || repeated.Rollback != nil || repeated.Draft.Text != wantDraft {
		t.Fatalf("reopened %d draft bytes, receipt %+v, error %v; want the same draft without another receipt", len(repeated.Draft.Text), repeated.Rollback, err)
	}
	if _, err := connection.CaptureAttachments(ctx, repeated.Draft.Message); err == nil || !strings.Contains(err.Error(), "message text has") {
		t.Fatalf("prepare oversized recovered draft = %v; want the send limit before dispatch", err)
	}
	current, err := connection.GetSession(ctx, created.ID)
	if err != nil || len(current.Runs) != 2 || current.Runs[0].ID != kept || current.Runs[1].ID != later {
		t.Fatalf("Runs after recovery = %+v, %v; want the surviving and later Runs", current.Runs, err)
	}
	if _, err := restarted.StashDraft(created.ID, repeated.Draft); err != nil {
		t.Fatal(err)
	}
	if err := restarted.Close(); err != nil {
		t.Fatal(err)
	}
	edited := openTestWorkbench(t, directory)
	stashes := edited.Stashes()
	if len(stashes) != 1 || stashes[0].Message.Text != wantDraft {
		t.Fatal("stashed draft did not retain the recovered text")
	}
	if err := edited.SaveDraft(created.ID, stashes[0].Draft()); err != nil {
		t.Fatal(err)
	}
	if err := edited.MoveDraftToHistory(created.ID, stashes[0].Message); err != nil {
		t.Fatalf("clear the recovered draft into prompt history: %v", err)
	}
	if err := edited.Close(); err != nil {
		t.Fatal(err)
	}
	edited = openTestWorkbench(t, directory)
	if _, exists := edited.Draft(created.ID); exists {
		t.Fatal("cleared draft survived the move to history")
	}
	history := edited.History()
	if len(history) == 0 || history[len(history)-1].Text != wantDraft {
		t.Fatal("cleared draft was lost when prompt history reopened")
	}
	amended := authoring.Message{Text: droppedInput}
	if err := edited.SaveDraft(created.ID, workbench.Draft{Message: amended}); err != nil {
		t.Fatal(err)
	}
	ready, err := edited.ActivateSession(activation)
	if err != nil || !ready.Draft.Message.Equal(amended) {
		t.Fatalf("edited %d draft bytes, error %v; want shortened draft", len(ready.Draft.Text), err)
	}
	startRun(ready.Draft.Text)
}
