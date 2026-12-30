package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

const (
	activeChildCancelKey    = "original-active-child-cancellation"
	activeChildCancelReason = "Cancel one currently running delegate"
	activeChildInstruction  = "wait for the caller to cancel this child"
)

func TestLaterStopOfARunningChildJoinsTheFirst(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	modelStarted, modelCanceled, modelReturn := make(chan struct{}), make(chan struct{}), make(chan struct{})
	releaseModel := sync.OnceFunc(func() { close(modelReturn) })
	model := activeChildCancellationModel(func(ctx context.Context) (*chat.Response, error) {
		close(modelStarted)
		<-ctx.Done()
		close(modelCanceled)
		<-modelReturn
		return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: ctx.Err()}
	})
	host, api, _ := openProtocolRuntime(t, model)
	defer releaseModel()

	ctx := t.Context()
	child := startCancelableActiveChild(t, ctx, api, modelStarted, home)
	request := cancelRequest(t, api, child.ID, activeChildCancelReason)
	reply, err := stopRun(ctx, host, request, protocol.CommandOptions{IdempotencyKey: activeChildCancelKey, WaitMs: new(50)})
	requireStopRequested(t, reply, err, child.ID)
	waitForSignal(t, modelCanceled, "the stop reaching the child's model")
	later := request
	later.Reason = laterCancelReason
	reply, err = stopRun(ctx, host, later, acceptedStop(laterCancelKey))
	requireStopRequested(t, reply, err, child.ID)
	waitForRunOutcomeAfter(t, ctx, api, child.RootRunID, runoutcome.Completed, releaseModel)
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	if controls := childHostCancelControls(readWaitingChildScopeLog(t, home)); controls != 1 {
		t.Errorf("the child has %d durable cancellation controls, want one", controls)
	}
	restarted, cold, _ := openProtocolRuntime(t, newReplyStub("the canceled child is already terminal"))
	reply, err = stopRun(ctx, restarted, request, stopKey(activeChildCancelKey))
	requireStopEnded(t, reply, err, child.ID, runoutcome.Canceled, activeChildCancelReason)
	spawning := spawningItem(t, ctx, cold, child)
	if spawning.State != protocol.ItemCanceled || spawning.Body.Problem == nil || spawning.Body.Problem.Code != protocol.ProblemChildRunCanceled {
		t.Errorf("the original parent Tool Item did not record its child cancellation: %+v", spawning)
	}
}

func TestChildCancellationWaitsForAPauseThatIsStillSettling(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	modelStarted, ask := make(chan struct{}), make(chan struct{})
	model := activeChildCancellationModel(func(ctx context.Context) (*chat.Response, error) {
		close(modelStarted)
		select {
		case <-ask:
			return toolCallResponse(chat.ToolCall{
				ID: "child_question", Name: string(builtin.AskUser),
				Arguments: `{"questions":[{"question":"Keep the child running?"}]}`,
			}), nil
		case <-ctx.Done():
			return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: ctx.Err()}
		}
	})
	stores, parked, releasePark := holdCommitReply(t, home, parkCommit)
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
	defer releasePark()

	ctx := t.Context()
	child := startCancelableActiveChild(t, ctx, api, modelStarted, home)
	request := cancelRequest(t, api, child.ID, activeChildCancelReason)
	close(ask)
	waitForSignal(t, parked, "the committed pause before its owner settles")
	reply, err := stopRun(ctx, host, request, acceptedStop(activeChildCancelKey))
	requireStopRequested(t, reply, err, child.ID)

	waitForRunOutcomeAfter(t, ctx, api, child.RootRunID, runoutcome.Completed, releasePark)
	reply, err = stopRun(ctx, host, request, stopKey(activeChildCancelKey))
	requireStopEnded(t, reply, err, child.ID, runoutcome.Canceled, request.Reason)
	if controls := childHostCancelControls(readWaitingChildScopeLog(t, home)); controls != 1 {
		t.Fatalf("live-to-parked cancellation wrote %d child controls, want one", controls)
	}
}

func TestRefusedChildTerminalKeepsItsSpawningItemOpen(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	refusal := registerRunEndRefusal(t)
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	entered := make(chan struct{})
	host, api, _ := openProtocolRuntime(t, cancelableActiveChildModel(entered))

	ctx := t.Context()
	child := startCancelableActiveChild(t, ctx, api, entered, home)
	refusal.install(t, home, canceledRun)
	request := cancelRequest(t, api, child.ID, activeChildCancelReason)
	reply, err := stopRun(ctx, host, request, acceptedStop(activeChildCancelKey))
	requireStopRequested(t, reply, err, child.ID)
	waitForSignal(t, refusal.refused, "SQLite's refusal of the canceled child")
	if spawning := spawningItem(t, ctx, api, child); spawning.State != protocol.ItemOpen {
		t.Fatalf("the spawning Item escaped the refused transaction: %+v", spawning)
	}
	waitForRunOutcomeAfter(t, ctx, api, child.ID, runoutcome.Canceled, func() { refusal.drop(t, home) })
	reply, err = stopRun(ctx, host, request, stopKey(activeChildCancelKey))
	requireStopEnded(t, reply, err, child.ID, runoutcome.Canceled, request.Reason)
}

func cancelableActiveChildModel(entered chan<- struct{}) chat.Model {
	return activeChildCancellationModel(func(ctx context.Context) (*chat.Response, error) {
		close(entered)
		<-ctx.Done()
		return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: ctx.Err()}
	})
}

func activeChildCancellationModel(child func(context.Context) (*chat.Response, error)) chat.Model {
	return chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		var gotResult bool
		for _, message := range request.Messages {
			if message.Role == chat.RoleUser && strings.Contains(message.Text(), activeChildInstruction) {
				return child(ctx)
			}
			gotResult = gotResult || message.Role == chat.RoleTool
		}
		content := chat.NewAssistantMessage(chat.NewTextPart("parent completed after the child"))
		reason := chat.FinishReasonStop
		if len(request.Tools) > 0 && !gotResult {
			args, err := json.Marshal(struct {
				Summary      string `json:"summary"`
				Instructions string `json:"instructions"`
			}{Summary: "a single delegate", Instructions: activeChildInstruction})
			if err != nil {
				return nil, err
			}
			content = chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
				ID: "delegate", Name: "delegate_task", Arguments: string(args),
			}))
			reason = chat.FinishReasonToolCalls
		}
		return chat.NewResponse(&content, reason,
			&chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})
}

func startCancelableActiveChild(t *testing.T, ctx context.Context, api *protocolFixture, entered <-chan struct{}, home string) protocol.Run {
	t.Helper()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel a live delegate",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, _, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "start the delegate"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, entered, "the active child model")
	listed, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range listed.Data {
		if value.ParentRunID == started.RunID && value.Status == protocol.RunStatusRunning {
			return value
		}
	}
	t.Fatalf("no original running child in %+v", listed.Data)
	return protocol.Run{}
}

func spawningItem(t *testing.T, ctx context.Context, api *protocolFixture, child protocol.Run) protocol.Item {
	t.Helper()
	items, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{SessionKey: child.Key(), RunID: child.ParentRunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items.Data {
		if item.ID == child.SpawnedByItemID {
			return item
		}
	}
	t.Fatalf("the parent lost the Item that started child %s", child.ID)
	return protocol.Item{}
}

func waitForRunOutcomeAfter(t *testing.T, ctx context.Context, api *protocolFixture, runID string, outcome runoutcome.Kind, release func()) {
	t.Helper()
	watching, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](watching, "runtime.watch", protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicRuns}},
	})
	if err != nil {
		t.Fatal(err)
	}
	release()
	for event, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		if event.Resync == nil && (!event.Affects(protocol.TopicRuns) || event.Invalidate.Ref == nil || *event.Invalidate.Ref != (protocol.Ref{Type: "Run", ID: runID})) {
			continue
		}
		root, err := api.query[*protocol.RunDetail](watching, "runs.get", getRunRequest(t, api, runID))
		if err != nil {
			t.Fatal(err)
		}
		if root.Run.Status == protocol.RunStatusFinished {
			if root.Run.Outcome == nil || root.Run.Outcome.Kind != outcome {
				t.Fatalf("Run did not finish as %s: %+v", outcome, root)
			}
			return
		}
	}
	root, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, runID))
	t.Fatalf("the Run's terminal notification was not observed: %v, Run = %+v, read = %v", watching.Err(), root, err)
}

func childHostCancelControls(history scoperun.Log) int {
	var controls int
	for _, entry := range history.Entries {
		if control, ok := entry.Record.(scoperun.ControlRequested); ok && control.Process != history.Root &&
			control.Kind == scoperun.ControlKindCancel {
			controls++
		}
	}
	return controls
}
