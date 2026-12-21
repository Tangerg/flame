package bootstrap

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestUnsettledModelPreviewStaysIncomplete(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	cfg := protocolRuntimeConfig(t, stores, incompleteObservationModel{})
	cfg.modelProviders = observationResolver{modelProviderAdapters: cfg.modelProviders}
	host, api := buildProtocolRuntime(t, cfg, home)
	questionCrashDatabase(t, home, `CREATE TRIGGER refuse_failed_model_publication BEFORE UPDATE OF state ON model_invocations
		WHEN NEW.state = 'failed'
		BEGIN SELECT RAISE(ABORT, 'failed model publication refused'); END`)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "keep unsettled output incomplete",
	}})
	if err != nil {
		t.Fatal(err)
	}
	window := protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: session.ID}, Previews: new(true)}
	start, events, err := api.subscribe[*protocol.WatchStart, protocol.SessionEvent](ctx, "sessions.watch", window)
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.StartRunRequest{Target: existingTarget(&start.View.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "produce only a fragment"}}}
	started, err := host.Endpoint().Call[protocol.StartRunRequest, *protocol.Started](ctx, delivery.RunsStart, request, protocol.CommandOptions{IdempotencyKey: "incomplete-publication"})
	if err != nil {
		t.Fatal(err)
	}
	var previewID, itemID string
	var offset int
	var lost bool
	for event, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		if err := protocol.ValidateWireTree(event); err != nil {
			t.Fatal(err)
		}
		if part := event.Preview; part != nil {
			if previewID == "" {
				previewID, itemID = part.PreviewID, part.ItemID
			}
			if part.PreviewID != previewID || part.ItemID != itemID || part.RunID != started.RunID || part.Channel != "text" || part.Offset != strconv.Itoa(offset) || strings.Contains(part.Text, "before") || strings.Contains(part.Text, "after") {
				t.Fatalf("unexpected preview: %+v", part)
			}
			offset += len(part.Text)
		}
		if change := event.Change; change != nil && change.Info != nil {
			current := change.Info.Current.Latest
			if current != nil && current.ID == started.RunID && current.Status == protocol.RunStatusFinished {
				lost = current.Outcome != nil && current.Outcome.Kind == runoutcome.Lost
			}
		}
		if lost && offset != 0 {
			break
		}
	}
	if !lost || itemID == "" || offset == 0 {
		t.Fatalf("session did not publish text and the lost Run: preview=%q, lost=%t", itemID, lost)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	questionCrashDatabase(t, home, "DROP TRIGGER refuse_failed_model_publication")
	_, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
	finished, err := reader.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("run got %+v, error %v, want Lost with the refused model settlement", finished, err)
	}
	calls, err := reader.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 || calls.Data[0].State != protocol.ModelInvocationUnknown {
		t.Fatalf("unsettled logical call = %+v, error %v", calls, err)
	}
	items, err := reader.query[*protocol.Page[protocol.Item]](ctx, "items.list", protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	observations := 0
	for _, item := range items.Data {
		switch item.Kind {
		case protocol.ItemAssistant:
			observations++
			if item.ID != itemID {
				t.Errorf("recovered %s has Item ID %q, want original preview %q", item.Kind, item.ID, itemID)
			}
			if item.State != protocol.ItemFailed {
				t.Errorf("unsettled model %s persisted as %s, want incomplete", item.Kind, item.State)
			}
		case protocol.ItemTool:
			t.Fatal("unsettled tool proposal became executable")
		}
	}
	if observations != 1 {
		t.Fatalf("unsettled text observations = %d, want 1", observations)
	}
}
