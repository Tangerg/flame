package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"iter"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

const (
	waitingChildEnv    = "FLAME_TEST_WAITING_CHILD_CANCEL"
	waitingChildKey    = "original-waiting-child-cancel"
	waitingChildReason = "Cancel the originally interrupted sibling"
)

type waitingChildCut struct {
	CanceledRunID   string `json:"canceledRunId"`
	SurvivingRunID  string `json:"survivingRunId"`
	SurvivingItemID string `json:"survivingItemId"`
}

func TestWaitingChildCancellationCrashHelper(t *testing.T) {
	path := os.Getenv(waitingChildEnv)
	if path == "" {
		return
	}
	host, api, _ := openProtocolRuntime(t, waitingSiblingModel())

	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, os.Getenv("FLAME_HOME")), Title: "cancel waiting sibling",
	}})
	if err != nil {
		t.Fatal(err)
	}
	opening, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both siblings"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "first waiting sibling")
	pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: opening.RunID})
	if err != nil || len(pending.Data) != 2 {
		t.Fatalf("open requests = %+v, %v; want one of each waiting sibling", pending, err)
	}
	canceledRunID := pending.Data[0].RunID
	request := saveCancelRequest(t, path, cancelRequest(t, api, canceledRunID, waitingChildReason))
	reply, err := stopRun(ctx, host, request, stopKey(waitingChildKey))
	requireStopEnded(t, reply, err, canceledRunID, runoutcome.Canceled, waitingChildReason)
	survivor := awaitSurvivingSibling(t, ctx, api, opening.RunID, canceledRunID)
	data, err := json.Marshal(waitingChildCut{CanceledRunID: canceledRunID, SurvivingRunID: survivor.RunID, SurvivingItemID: survivor.ItemID})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	os.Exit(commandCrashExit)
}

func awaitSurvivingSibling(t *testing.T, ctx context.Context, api *protocolFixture, rootRunID, canceledRunID string) protocol.Request {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicRequests}},
	})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	for {
		pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: rootRunID})
		if err != nil {
			t.Fatal(err)
		}
		if len(pending.Data) == 1 {
			survivor := pending.Data[0]
			if survivor.RunID != canceledRunID && survivor.RunID != rootRunID {
				return survivor
			}
		}
		_, err, ok := next()
		if err != nil || !ok {
			t.Fatalf("the surviving sibling did not commit its question after cancellation: %+v, %v, %v", pending, err, ctx.Err())
		}
	}
}

func TestSiblingOfACanceledChildKeepsItsQuestionAcrossRestart(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "original-child-cancel-outcome.json")
	requireCrash(t, "TestWaitingChildCancellationCrashHelper", waitingChildEnv+"="+path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cut waitingChildCut
	if err := json.Unmarshal(data, &cut); err != nil {
		t.Fatal(err)
	}

	host, api, _ := openProtocolRuntime(t, waitingSiblingModel())

	ctx := t.Context()
	child, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, cut.CanceledRunID))
	if err != nil || child.Run.ParentRunID == "" {
		t.Fatalf("canceled child history: %+v, %v", child, err)
	}
	answerWaitingSibling(t, ctx, api, child.Run.RootRunID, cut)
	finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, child.Run.RootRunID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed ||
		finished.Run.Status != protocol.RunStatusFinished {
		t.Fatalf("the parent did not complete after its answered child: %+v, %v", finished, err)
	}

	recovered, err := stopRun(ctx, host, loadCancelRequest(t, path), stopKey(waitingChildKey))
	requireStopEnded(t, recovered, err, cut.CanceledRunID, runoutcome.Canceled, waitingChildReason)
}

func answerWaitingSibling(t *testing.T, ctx context.Context, api *protocolFixture, rootRunID string, cut waitingChildCut) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: rootRunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("the surviving sibling did not retain its question %q: %+v, %v", cut.SurvivingItemID, pending, err)
	}
	survivor := pending.Data[0]
	if survivor.RunID != cut.SurvivingRunID || survivor.ItemID != cut.SurvivingItemID {
		t.Fatalf("the surviving question changed across restart: %+v, want %s / %s", survivor, cut.SurvivingRunID, cut.SurvivingItemID)
	}
	_, events, err := api.respondObserved(ctx, replyTo(survivor, "Yes"))
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "answered surviving sibling")
	waitForProtocolRunTerminal(t, ctx, api, rootRunID)
}
