package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestRootCancellationWhileChildrenAreStarting(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}

	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := cancelTreeScript{childEntered: make(chan string, 2)}
	stores, committed, releaseStart := holdCommitReply(t, home, "AFTER INSERT ON runs WHEN NEW.parent_run_id IS NOT NULL")
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
	defer releaseStart()
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel the root during child start",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both children"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, committed, "the committed child start")

	const reason = "stop the tree during child publication"
	reply, err := stopRun(ctx, host, cancelRequest(t, api, started.RunID, reason), acceptedStop(activeRootCancelKey))
	requireStopRequested(t, reply, err, started.RunID)
	waitForRunOutcomeAfter(t, ctx, api, started.RunID, runoutcome.Canceled, releaseStart)
	awaitBoundary(t, events, "the canceled root stream")
	listed, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Data) < 2 {
		t.Fatal("cancellation lost the committed child")
	}
	for _, current := range listed.Data {
		if current.Outcome == nil || current.Outcome.Kind != runoutcome.Canceled || current.Outcome.Detail != reason {
			t.Fatalf("run %s did not settle the original cancellation: %+v", current.ID, current.Outcome)
		}
	}
}

func TestListedChildAcceptsCancellationBeforeItsStartReply(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	stores, committed, release := holdCommitReply(t, home, "AFTER INSERT ON runs WHEN NEW.parent_run_id IS NOT NULL")
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, cancelableActiveChildModel(make(chan struct{}))))
	defer release()
	ctx := t.Context()
	child := startCancelableActiveChild(t, ctx, api, committed, home)
	const reason = "cancel the delegate just listed"
	reply, err := stopRun(ctx, host, cancelRequest(t, api, child.ID, reason), acceptedStop(activeChildCancelKey))
	requireStopRequested(t, reply, err, child.ID)
	waitForRunOutcomeAfter(t, ctx, api, child.ID, runoutcome.Canceled, release)
	result, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, child.ID))
	if err != nil || result.Run.Outcome == nil || result.Run.Outcome.Detail != reason {
		t.Fatalf("original command did not settle the listed child: %+v, %v", result, err)
	}
}
