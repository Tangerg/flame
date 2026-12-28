package bootstrap

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/invocation"
)

const (
	activeRootCancelKey    = "original-active-root-cancellation"
	activeRootCancelReason = "Cancel the active root"
	laterCancelKey         = "later-cancellation-of-the-same-run"
	laterCancelReason      = "Cancel it for another reason"
)

func TestLaterStopOfARunningRootJoinsTheFirst(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	modelStarted, modelCanceled, modelReturn := make(chan struct{}), make(chan struct{}), make(chan struct{})
	releaseModel := sync.OnceFunc(func() { close(modelReturn) })
	model := chat.ModelFunc(func(ctx context.Context, _ *chat.Request) (*chat.Response, error) {
		close(modelStarted)
		<-ctx.Done()
		close(modelCanceled)
		<-modelReturn
		return nil, &invocation.Failure{Kind: invocation.FailureNotExecuted, Cause: ctx.Err()}
	})
	host, api, _ := openProtocolRuntime(t, model)
	defer releaseModel()
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "stop a live root twice",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "begin an active turn"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, modelStarted, "the original model invocation")

	request := cancelRequest(t, api, started.RunID, activeRootCancelReason)
	reply, err := stopRun(ctx, host, request, protocol.CommandOptions{IdempotencyKey: activeRootCancelKey, WaitMs: new(50)})
	requireStopRequested(t, reply, err, started.RunID)
	stopping, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, started.RunID))
	if err != nil || !stopping.Run.Stopping || stopping.Run.Actions.Cancel.Allowed() {
		t.Fatalf("the Run does not show that it is being stopped: %+v, %v", stopping, err)
	}
	waitForSignal(t, modelCanceled, "the stop reaching the model")
	later := request
	later.Reason = laterCancelReason
	reply, err = stopRun(ctx, host, later, acceptedStop(laterCancelKey))
	requireStopRequested(t, reply, err, started.RunID)
	releaseModel()
	awaitBoundary(t, events, "settlement of the original Run")
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	history := readWaitingChildScopeLog(t, home)
	if controls := waitingChildHostControls(history, history.Root.String()); controls != 1 {
		t.Errorf("the original Run has %d durable cancellation controls, want one", controls)
	}
	restarted, _, _ := openProtocolRuntime(t, newReplyStub("the canceled Run must remain settled"))
	reply, err = stopRun(ctx, restarted, request, stopKey(activeRootCancelKey))
	requireStopEnded(t, reply, err, started.RunID, runoutcome.Canceled, activeRootCancelReason)
	reply, err = stopRun(ctx, restarted, later, stopKey(laterCancelKey))
	requireStopEnded(t, reply, err, started.RunID, runoutcome.Canceled, activeRootCancelReason)
}

func TestRootCancellationWaitsForAPauseThatIsStillSettling(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	stores, parked, releasePark := holdCommitReply(t, home, parkCommit)
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model), home)
	defer releasePark()
	ctx := t.Context()
	request := startCancelableActiveRoot(t, ctx, api, model, home)
	close(model.releaseFirstCall)
	waitForSignal(t, parked, "the committed pause before its owner settles")
	reply, err := stopRun(ctx, host, request, acceptedStop(activeRootCancelKey))
	requireStopRequested(t, reply, err, request.RunID)

	waitForRunOutcomeAfter(t, ctx, api, request.RunID, runoutcome.Canceled, releasePark)
	reply, err = stopRun(ctx, host, request, stopKey(activeRootCancelKey))
	requireStopEnded(t, reply, err, request.RunID, runoutcome.Canceled, request.Reason)
	history := readWaitingChildScopeLog(t, home)
	if controls := waitingChildHostControls(history, history.Root.String()); controls != 0 {
		t.Fatalf("the parked cancellation also submitted %d live controls", controls)
	}
}

func TestRootCancellationStopsTheRunItsAnswerIsResuming(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	stores, resumed, releaseResume := holdCommitReply(t, home, resumeCommit)
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model), home)
	defer releaseResume()
	fixture := &protocolLifecycleFixture{t: t, home: home, ctx: t.Context(), model: model, host: host, api: api, stores: stores}
	question := fixture.startAndPark(fixture.ctx)
	request := cancelRequest(t, api, fixture.started.RunID, "The answer came too late")

	type answer struct {
		value *protocol.Responded
		err   error
	}
	answers := make(chan answer, 1)
	go func() {
		value, err := api.command[*protocol.Responded](fixture.ctx, "runs.respond", replyTo(question, "Yes"))
		answers <- answer{value, err}
	}()
	waitForSignal(t, resumed, "the committed answer before its Run continues")
	reply, err := stopRun(fixture.ctx, host, request, acceptedStop(activeRootCancelKey))
	requireStopRequested(t, reply, err, request.RunID)

	var page *protocol.Page[protocol.Run]
	var readErr error
	listed := make(chan struct{})
	go func() {
		defer close(listed)
		page, readErr = api.query[*protocol.Page[protocol.Run]](fixture.ctx, "runs.list", protocol.ListRunsRequest{SessionID: request.SessionID})
	}()
	waitForSignal(t, listed, "the committed Run while activation is pending")
	if readErr != nil || len(page.Data) != 1 {
		t.Fatalf("listing the resuming Run: %+v, %v", page, readErr)
	}
	if current := page.Data[0]; current.ID != request.RunID || current.Status != protocol.RunStatusRunning || !current.Stopping || current.Recovering {
		t.Fatalf("resumed Run lost its owner or stop: %+v", current)
	}

	releaseResume()
	if accepted := <-answers; accepted.err != nil || len(accepted.value.Resolutions) != 1 {
		t.Fatalf("the stop took back the accepted answer: %+v, %v", accepted.value, accepted.err)
	}
	reply, err = stopRun(fixture.ctx, host, request, stopKey(activeRootCancelKey))
	requireStopEnded(t, reply, err, request.RunID, runoutcome.Canceled, request.Reason)
	if calls := model.calls.Load(); calls != 1 {
		t.Fatalf("the stopped Run made %d model calls, want only the one before its question", calls)
	}
}

func TestRefusedTerminalWriteKeepsTheStopInForce(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}
	refusal := registerCanceledRunRefusal(t)
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	host, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	request := startCancelableActiveRoot(t, ctx, api, model, home)
	refusal.install(t, home)
	reply, err := stopRun(ctx, host, request, acceptedStop(activeRootCancelKey))
	requireStopRequested(t, reply, err, request.RunID)
	waitForSignal(t, refusal.refused, "SQLite's refusal of the canceled Run")
	current, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: request.SessionKey, RunID: request.RunID})
	if err != nil || current.Run.Status != protocol.RunStatusRunning || !current.Run.Stopping || current.Run.Outcome != nil {
		t.Fatalf("the refused write changed the Run: %+v, %v", current, err)
	}
	if hasConfirmedScopeRootCancellation(readWaitingChildScopeLog(t, home)) {
		t.Fatal("the Scope Exit escaped the refused transaction")
	}
	waitForRunOutcomeAfter(t, ctx, api, request.RunID, runoutcome.Canceled, func() { refusal.drop(t, home) })
	reply, err = stopRun(ctx, host, request, stopKey(activeRootCancelKey))
	requireStopEnded(t, reply, err, request.RunID, runoutcome.Canceled, request.Reason)
}

func TestRefusedRootCancellationCannotOverwriteANewerWriter(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}
	refusal := registerCanceledRunRefusal(t)
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	host, api, stores := openProtocolRuntime(t, model)
	ctx := t.Context()
	request := startCancelableActiveRoot(t, ctx, api, model, home)
	refusal.install(t, home)
	stop := stopAside(ctx, host, request, stopKey(activeRootCancelKey))
	waitForSignal(t, refusal.refused, "SQLite's refusal of the canceled Run")

	sessionID, err := identity.ParseSession(request.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	store := stores.ExecutorCheckpoints
	history := readWaitingChildScopeLog(t, home)
	previous, ok, err := store.LoadExecutionTree(ctx, sessionID, history.Root.String())
	if err != nil || !ok {
		t.Fatalf("load original execution head: %+v, %v", previous, err)
	}
	batch, err := scoperun.NewBatch(history.Root, history.Epoch(), history.Head(), scoperun.Activated{Writer: "newer-writer"})
	if err != nil {
		t.Fatal(err)
	}
	activation, err := runs.NewExecutionTreeUpdate(sessionID, previous, batch)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveExecutionTree(ctx, activation); err != nil {
		t.Fatal(err)
	}
	refusal.drop(t, home)

	final := waitForProtocolRunTerminal(t, ctx, api, request.RunID)
	if final.Run.Outcome == nil || final.Run.Outcome.Kind == runoutcome.Canceled || final.Run.Outcome.Kind == runoutcome.Completed {
		t.Fatalf("stale writer published an uncommitted outcome: %+v", final.Run.Outcome)
	}
	reply, err := awaitStop(t, stop)
	requireStopEnded(t, reply, err, request.RunID, final.Run.Outcome.Kind, final.Run.Outcome.Detail)
	if current, found, err := store.LoadExecutionTree(ctx, sessionID, history.Root.String()); err != nil || !found || current != activation.Head() {
		t.Fatalf("stale writer changed the new head: %+v, %v", current, err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	_, cold, _ := openProtocolRuntime(t, newReplyStub("must not replay"))
	recovered, err := cold.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: request.SessionKey, RunID: request.RunID})
	if err != nil || !reflect.DeepEqual(recovered, final) {
		t.Fatalf("restart changed the stale writer outcome: %+v, %v", recovered, err)
	}
}

func startCancelableActiveRoot(t *testing.T, ctx context.Context, api *protocolFixture, model *lifecycleModel, home string) protocol.CancelRunRequest {
	t.Helper()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel a live root",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, _, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "begin an active turn"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.firstCallStarted, "the active root's original model")
	return cancelRequest(t, api, started.RunID, activeRootCancelReason)
}
