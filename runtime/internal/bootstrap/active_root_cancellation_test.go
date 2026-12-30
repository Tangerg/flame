package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

const (
	activeRootCancelKey    = "original-active-root-cancellation"
	activeRootCancelReason = "Cancel the active root"
	laterCancelKey         = "later-cancellation-of-the-same-run"
	laterCancelReason      = "Cancel it for another reason"
)

func holdModelOnStop(started, stopped chan<- struct{}, finish <-chan struct{}) chat.Model {
	return chat.ModelFunc(func(ctx context.Context, _ *chat.Request) (*chat.Response, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		<-finish
		return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: ctx.Err()}
	})
}

// The model is resolved again for dispatch. That context observes the stop
// before the provider has been called, while the input commit is still pending.
type dispatchProvider struct {
	modelProviders
	last atomic.Pointer[context.Context]
}

func (p *dispatchProvider) ResolveChat(ctx context.Context, selection flamemodel.Selection) (modeladapter.Chat, error) {
	p.last.Store(&ctx)
	return p.modelProviders.ResolveChat(ctx, selection)
}

func TestStopDuringCallAdmission(t *testing.T) {
	const modelStart = "AFTER UPDATE OF applied_call_id ON session_inputs WHEN NEW.applied_call_id IS NOT NULL"
	const toolStart = "AFTER INSERT ON tool_invocations WHEN NEW.state = 'started'"
	for _, test := range []struct {
		name string
		call chat.ToolCall
	}{
		{name: "model"},
		{name: "shell", call: shellCall("printf ran > effect", false)},
		{name: "delegate", call: chat.ToolCall{
			Name: "delegate_task", Arguments: `{"summary":"A","instructions":"child work A"}`,
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
				return
			}
			home, work := t.TempDir(), t.TempDir()
			t.Setenv("FLAME_HOME", home)
			trigger := modelStart
			var expected int64
			if test.call.Name != "" {
				trigger, expected = toolStart, 1
			}
			stores, committed, release := holdCommitReply(t, home, trigger)
			defer release()
			var calls atomic.Int64
			model := chat.ModelFunc(func(ctx context.Context, _ *chat.Request) (*chat.Response, error) {
				if calls.Add(1) > expected {
					t.Error("the model received a canceled dispatch")
					return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: context.Canceled}
				}
				call := test.call
				call.ID = "first"
				return toolCallResponse(call), nil
			})
			cfg := protocolRuntimeConfig(t, stores, model)
			cfg.approvalMode = approval.ModeYolo
			providers := &dispatchProvider{modelProviders: cfg.modelProviders}
			cfg.modelProviders = providers
			host, api := buildProtocolRuntime(t, cfg)
			ctx := t.Context()
			session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{
				SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, work)},
			})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "stop before dispatch"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			waitForSignal(t, committed, "the call start commit")
			request := cancelRequest(t, api, started.RunID, activeRootCancelReason)
			reply, err := stopRun(ctx, host, request, acceptedStop(activeRootCancelKey))
			requireStopRequested(t, reply, err, started.RunID)
			if trigger == modelStart {
				dispatch := *providers.last.Load()
				waitForSignal(t, dispatch.Done(), "the cancellation reaching the dispatch")
			}
			get := getRunRequest(t, api, started.RunID)
			stopping, err := api.query[*protocol.RunDetail](ctx, "runs.get", get)
			if err != nil || !stopping.Run.Stopping || stopping.Run.Outcome != nil {
				t.Fatalf("stop before the commit reply: %+v, %v", stopping, err)
			}
			release()
			awaitBoundary(t, events, "the stopped Run")
			final, err := api.query[*protocol.RunDetail](ctx, "runs.get", get)
			if err != nil {
				t.Fatal(err)
			}
			if outcome := final.Run.Outcome; outcome == nil || outcome.Kind != runoutcome.Canceled || outcome.LossReason != "" {
				t.Fatalf("stop during admission ended with %+v", outcome)
			}
			if final.Run.Usage.Calls != expected || calls.Load() != expected {
				t.Fatalf("model calls recorded %d, received %d, want %d", final.Run.Usage.Calls, calls.Load(), expected)
			}
			reply, err = stopRun(ctx, host, request, stopKey(activeRootCancelKey))
			requireStopEnded(t, reply, err, started.RunID, runoutcome.Canceled, request.Reason)
			if trigger != toolStart {
				return
			}
			page, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{
				SessionKey: session.Key(), RunID: started.RunID, Order: protocol.ItemOrderAsc,
			})
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, entry := range page.Data {
				if entry.Body.Type != protocol.BodyTool {
					continue
				}
				found++
				if entry.State != protocol.ItemCanceled || entry.Body.Problem == nil ||
					entry.Body.Problem.Code != protocol.ProblemToolCanceled ||
					len(entry.Body.Effects) != 0 || len(entry.Body.ChildIDs) != 0 {
					t.Errorf("expected a canceled call without effects: %+v", entry)
				}
			}
			if found != 1 {
				t.Errorf("got %d tool calls, want one cancellation", found)
			}
			if _, err := os.Stat(filepath.Join(work, "effect")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("the stopped tool wrote to the workspace: %v", err)
			}
			listed, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
			if err != nil || len(listed.Data) != 1 {
				t.Fatalf("the stopped call started a child: %+v, %v", listed, err)
			}
		})
	}
}

func TestLaterStopOfARunningRootJoinsTheFirst(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	modelStarted, modelCanceled, modelReturn := make(chan struct{}), make(chan struct{}), make(chan struct{})
	releaseModel := sync.OnceFunc(func() { close(modelReturn) })
	model := holdModelOnStop(modelStarted, modelCanceled, modelReturn)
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
	view, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	root := shownRun(view, started.RunID)
	if view.Info.Activity != protocol.SessionStatusStopping || root == nil || !root.Stopping || root.Actions != stopping.Run.Actions {
		t.Fatalf("session activity %q disagrees with the accepted stop: %+v", view.Info.Activity, root)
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
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	stores, parked, releasePark := holdCommitReply(t, home, parkCommit)
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
	defer releasePark()
	ctx := t.Context()
	request := startCancelableActiveRoot(t, ctx, api, model, home)
	close(model.releaseFirstCall)
	waitForSignal(t, parked, "the committed pause before its owner settles")
	reply, err := stopRun(ctx, host, request, acceptedStop(activeRootCancelKey))
	requireStopRequested(t, reply, err, request.RunID)
	current, err := api.query[*protocol.SessionInfo](ctx, delivery.SessionsGet, protocol.GetSessionRequest{SessionID: request.SessionID})
	if err != nil || current.Activity != protocol.SessionStatusStopping {
		t.Fatalf("accepted cancellation of a parked root: %+v, %v", current, err)
	}
	stopping, err := api.query[*protocol.Page[protocol.SessionCard]](ctx, delivery.SessionsList, protocol.ListSessionsRequest{Activity: protocol.SessionStatusStopping})
	if err != nil || len(stopping.Data) != 1 || stopping.Data[0].ID != current.ID || stopping.Data[0].Activity != current.Activity {
		t.Fatalf("stopping sessions dropped a parked root while it was being canceled: %+v, %v", stopping, err)
	}

	waitForRunOutcomeAfter(t, ctx, api, request.RunID, runoutcome.Canceled, releasePark)
	reply, err = stopRun(ctx, host, request, stopKey(activeRootCancelKey))
	requireStopEnded(t, reply, err, request.RunID, runoutcome.Canceled, request.Reason)
	history := readWaitingChildScopeLog(t, home)
	if controls := waitingChildHostControls(history, history.Root.String()); controls != 0 {
		t.Fatalf("the parked cancellation also submitted %d live controls", controls)
	}
}

func TestRootCancellationStopsTheRunItsAnswerIsResuming(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	stores, resumed, releaseResume := holdCommitReply(t, home, resumeCommit)
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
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
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	refusal := registerRunEndRefusal(t)
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	host, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	request := startCancelableActiveRoot(t, ctx, api, model, home)
	refusal.install(t, home, canceledRun)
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
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	refusal := registerRunEndRefusal(t)
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	host, api, stores := openProtocolRuntime(t, model)
	ctx := t.Context()
	request := startCancelableActiveRoot(t, ctx, api, model, home)
	refusal.install(t, home, canceledRun)
	stop := stopAside(ctx, host, request, stopKey(activeRootCancelKey))
	waitForSignal(t, refusal.refused, "SQLite's refusal of the canceled Run")

	runID, err := identity.ParseRun(request.RunID)
	if err != nil {
		t.Fatal(err)
	}
	store := stores.ExecutorCheckpoints
	history := readWaitingChildScopeLog(t, home)
	previous, ok, err := store.LoadExecutionTree(ctx, runID)
	if err != nil || !ok {
		t.Fatalf("load original execution head: %+v, %v", previous, err)
	}
	batch, err := scoperun.NewBatch(history.Root, history.Epoch(), history.Head(), scoperun.Activated{Writer: "newer-writer"})
	if err != nil {
		t.Fatal(err)
	}
	activation, err := runs.NewExecutionTreeUpdate(previous.ExecutionRoot, previous, batch)
	if err != nil {
		t.Fatal(err)
	}
	if appended, err := store.AppendExecutionTree(ctx, activation); err != nil || !appended {
		t.Fatalf("take over the execution: appended %v, %v", appended, err)
	}
	refusal.drop(t, home)

	final := waitForProtocolRunTerminal(t, ctx, api, request.RunID)
	if final.Run.Outcome == nil || final.Run.Outcome.Kind == runoutcome.Canceled || final.Run.Outcome.Kind == runoutcome.Completed {
		t.Fatalf("stale writer published an uncommitted outcome: %+v", final.Run.Outcome)
	}
	reply, err := awaitStop(t, stop)
	requireStopEnded(t, reply, err, request.RunID, final.Run.Outcome.Kind, final.Run.Outcome.Detail)
	if current, found, err := store.LoadExecutionTree(ctx, runID); err != nil || !found || current != activation.Head() {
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

type observedCommandStore struct {
	delivery.CommandStore
	absent func()
}

func (s observedCommandStore) InspectCommand(ctx context.Context, key string) (operation.CommandEvidence, bool, error) {
	record, found, err := s.CommandStore.InspectCommand(ctx, key)
	if key == activeRootCancelKey && !found && err == nil {
		s.absent()
	}
	return record, found, err
}

func TestLookupObservesAnAcceptedStopWhileItsCallerWaits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	started, stopped, finish := make(chan struct{}), make(chan struct{}), make(chan struct{})
	model := holdModelOnStop(started, stopped, finish)
	stores := openProtocolStores(t)
	host := assembleTestRuntime(t, protocolRuntimeConfig(t, stores, model))
	absent := make(chan struct{})
	host.application.delivery.Store = observedCommandStore{
		CommandStore: stores.Idempotency,
		absent:       sync.OnceFunc(func() { close(absent) }),
	}
	api := serveProtocolRuntime(t, host)
	release := sync.OnceFunc(func() { close(finish) })
	defer release()
	ctx, cancelLookup := context.WithCancel(t.Context())
	defer cancelLookup()
	session, err := api.command[*protocol.SessionInfo](ctx, delivery.SessionsCreate, protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "Stop receipt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	opening, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "start working"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, started, "opening the original turn")
	request := cancelRequest(t, api, opening.RunID, activeRootCancelReason)
	observations := make(chan protocol.OperationResult, 1)
	go func() {
		observations <- host.Endpoint().Invoke(ctx, delivery.CommandsGet, protocol.GetCommandRequest{
			Key: activeRootCancelKey, WaitMs: protocol.MaxCommandWaitMs,
		}, protocol.CommandOptions{})
	}()
	waitForSignal(t, absent, "the observer reading the unclaimed key")
	caller, cancel := context.WithCancel(ctx)
	defer cancel()
	reply := stopAside(caller, host, request, protocol.CommandOptions{IdempotencyKey: activeRootCancelKey, WaitMs: new(5_000)})
	waitForSignal(t, stopped, "stopping the original turn")
	select {
	case outcome := <-reply:
		t.Fatalf("stop returned before its acceptance reached the waiting lookup: %+v, %v", outcome.value, outcome.err)
	case observed := <-observations:
		lookup, err := observed.Response[*protocol.CommandLookup](delivery.CommandsGet.String())
		if err != nil || lookup.Receipt == nil || lookup.Receipt.Method != delivery.RunsCancel.String() || lookup.Outcome != protocol.DecisionDone {
			t.Fatalf("lost accepted stop: %+v %v", lookup, err)
		}
		replay := host.Endpoint().Invoke(ctx, delivery.RunsCancel, request, acceptedStop(activeRootCancelKey))
		repeated, err := replay.Response[*protocol.Cancellation](delivery.RunsCancel.String())
		requireStopRequested(t, repeated, err, request.RunID)
		if replay.Receipt == nil || !replay.Receipt.Equal(*lookup.Receipt) {
			t.Fatalf("replay receipt %+v differs from the observed admission %+v", replay.Receipt, lookup.Receipt)
		}
		cancel()
		response, err := awaitStop(t, reply)
		requireStopRequested(t, response, err, request.RunID)
		release()
		awaitBoundary(t, events, "the Run ending after its caller stopped waiting")
	}
}
