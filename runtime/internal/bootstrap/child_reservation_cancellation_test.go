package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
)

func TestRootCancellationWhileAChildReservesItsStart(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}

	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := delegateRestartModel{chat.ModelFunc(cancelTreeScript{childEntered: make(chan string, 2)}.Call)}
	stores, reserving, releaseReservation := holdCommitReply(t, home, "AFTER INSERT ON child_run_start_reservations")
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model), home)
	defer releaseReservation()
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel the root during child reservation",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both children"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collected := events
	waitForSignal(t, reserving, "the committed reservation before the child is admitted")

	const reason = "stop the tree before a child starts"
	reply, err := stopRun(ctx, host, cancelRequest(t, api, started.RunID, reason), acceptedStop(activeRootCancelKey))
	requireStopRequested(t, reply, err, started.RunID)
	waitForRunOutcomeAfter(t, ctx, api, started.RunID, runoutcome.Canceled, releaseReservation)
	awaitBoundary(t, collected, "the canceled root stream")
	root, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if root.Run.Outcome == nil || root.Run.Outcome.Detail != reason {
		t.Fatalf("the root did not settle the original cancellation: %+v", root.Run.Outcome)
	}
}

func TestListedChildAcceptsCancellationBeforeItsStartReply(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	stores, committed, release := holdCommitReply(t, home, "AFTER INSERT ON runs WHEN NEW.parent_run_id != ''")
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, cancelableActiveChildModel(make(chan struct{}))), home)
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
