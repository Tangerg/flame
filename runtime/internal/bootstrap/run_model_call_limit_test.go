package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestSessionCardReportsOnlyConfiguredCallLimits(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	change := protocol.SetSessionDefaultsRequest{
		SessionID: session.ID, Version: session.Defaults.Version, MaxModelCalls: protocol.Set(int64(0)),
	}
	r.mustFail(delivery.SessionsSetDefaults, change, fixtureCommandKey("zero"), protocol.ErrInvalidParams)

	check := func(key string, want int64) {
		t.Helper()
		saved := r.must(delivery.SessionsSetDefaults, change, fixtureCommandKey(key)).(*protocol.SessionDefaults)
		page := r.must(delivery.SessionsList, protocol.ListSessionsRequest{IDPrefix: session.ID}, "").(*protocol.Page[protocol.SessionCard])
		if saved.MaxModelCalls != want || len(page.Data) != 1 || !reflect.DeepEqual(page.Data[0].Defaults, *saved) {
			t.Fatalf("saved: %+v, catalog: %+v, want limit %d", saved, page, want)
		}
		change.Version = saved.Version
	}
	change.MaxModelCalls = protocol.Set(int64(7))
	check("set", 7)
	change.MaxModelCalls = protocol.Clear[int64]()
	check("clear", 0)
}

func checkCallBudget(t *testing.T, request *chat.Request, remaining, limit int) {
	t.Helper()
	marker := execution.RuntimeContextOpening(execution.RuntimeContextCallBudget)
	if limit == 0 {
		if requestContainsText(request, marker) {
			t.Error("a per-call budget leaked into a summary or an unlimited run")
		}
		return
	}
	var budgets []string
	for _, message := range request.Messages {
		if text := message.Text(); strings.HasPrefix(text, marker) {
			budgets = append(budgets, text)
		}
	}
	want := fmt.Sprintf("%d of %d", remaining, limit)
	if len(budgets) != 1 || !strings.Contains(budgets[0], " "+want+" ") {
		t.Errorf("model saw budgets %q, want one block with %s calls remaining", budgets, want)
	}
}

func TestRunModelCallLimitFollowsOriginalTreeAcrossRestart(t *testing.T) {
	const limit = 3
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var calls atomic.Int32
	child := chat.ToolCall{ID: "delegate_budget", Name: "delegate_task", Arguments: `{"summary":"Budgeted child","instructions":"waiting sibling A"}`}
	proceed := make(chan struct{})
	close(proceed)
	script := siblingRestartScript{
		delegations: []chat.Part{chat.NewToolCallPart(child)}, expectedResults: []string{child.ID},
		releaseA: proceed, calls: &calls,
	}
	model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		checkCallBudget(t, request, limit-int(calls.Load()), limit)
		return script.Call(ctx, request)
	})
	host, api, _ := openProtocolRuntime(t, model)

	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Run budget", WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	start := func(input []byte) protocol.OperationResult {
		return host.Endpoint().InvokeWire(t.Context(), delivery.RunsStart, input, protocol.CommandOptions{
			IdempotencyKey: fixtureCommandKey("budgeted-opening"),
		})
	}
	startInput := func(limit int) []byte {
		t.Helper()
		data, err := json.Marshal(protocol.StartRunRequest{Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Delegate the work"}}, Options: &protocol.RunOptions{RunSettings: protocol.RunSettings{MaxModelCalls: new(int64(limit))}}})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if invalid := start(startInput(0)); !errors.Is(invalid.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("zero budget was admitted: %v", invalid.Failure)
	}
	stream := observeBefore(t, ctx, api, session.ID)
	ack, err := start(startInput(limit)).Response[*protocol.Started](string(delivery.RunsStart))
	if err != nil {
		t.Fatal(err)
	}
	stream.rootID = ack.RunID
	awaitBoundary(t, stream, "budgeted child question")
	if got := calls.Load(); got != 2 {
		t.Fatalf("provider calls before restart = %d, want 2", got)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	host, api, _ = openProtocolRuntime(t, model)
	replay, err := start(startInput(limit)).Response[*protocol.Started](string(delivery.RunsStart))
	if err != nil || *replay != *ack {
		t.Fatalf("retried start changed the accepted Run: %+v, %v", replay, err)
	}
	if changed := start(startInput(limit + 1)); !errors.Is(changed.Failure, protocol.ErrKeyConflict) {
		t.Fatalf("retry changed the accepted Run's budget: %v", changed.Failure)
	}
	interrupts, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: ack.RunID})
	if err != nil || len(interrupts.Data) != 1 {
		t.Fatalf("reopened tree lost the child question: %+v, %v", interrupts, err)
	}
	question := interrupts.Data[0]
	resume := func() protocol.OperationResult {
		return host.Endpoint().Invoke(t.Context(), delivery.RunsRespond, replyTo(question, "Yes"), protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("budgeted-resume")})
	}
	stream = observeBefore(t, ctx, api, session.ID)
	stream.rootID = ack.RunID
	resumed, err := resume().Response[*protocol.Responded](string(delivery.RunsRespond))
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, stream, "budget exhaustion")
	again, err := resume().Response[*protocol.Responded](string(delivery.RunsRespond))
	if err != nil || !reflect.DeepEqual(again, resumed) {
		t.Fatalf("retry replaced the accepted continuation: %+v, %v", again, err)
	}
	finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, ack.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Failed || finished.Run.Outcome.Problem == nil {
		t.Fatalf("root did not stop with a definite failure: %+v", finished.Run.Outcome)
	}
	if finished.Run.Outcome.Problem.Code != protocol.ProblemModelCallLimit || finished.Options.MaxModelCalls == nil || *finished.Options.MaxModelCalls != limit || finished.LocalCallsUsed != limit || finished.Run.Usage.Calls != 1 {
		t.Fatalf("root options = %+v, usage = %+v, failure = %+v", finished.Options, finished.Run.Usage, finished.Run.Outcome.Problem)
	}
	childRun, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, question.RunID))
	if err != nil || childRun.Run.Outcome == nil || childRun.Run.Outcome.Kind != runoutcome.Completed || childRun.Run.Usage.Calls != 2 {
		t.Fatalf("child could not use the remaining original budget: %+v, %v", childRun, err)
	}
	catalog, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
	if err != nil || catalog.HasFailedChild {
		t.Fatalf("successful child appeared as a failure: %+v, %v", catalog, err)
	}
	if got := calls.Load(); got != limit {
		t.Fatalf("provider calls across the entire execution = %d, want %d", got, limit)
	}
	saved, err := api.exportArchive(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restoreArchive(ctx, host.Endpoint(), *saved); err != nil {
		t.Fatal(err)
	}
	retained, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, ack.RunID))
	if err != nil || retained.Options.MaxModelCalls == nil || *retained.Options.MaxModelCalls != limit || retained.Run.Outcome == nil ||
		retained.Run.Outcome.Problem == nil || retained.Run.Outcome.Problem.Code != protocol.ProblemModelCallLimit {
		t.Fatalf("portable history lost the original limit or refusal: %+v, %v", retained, err)
	}
}

func TestChildFailureRemainsAvailableOutsideTheTranscriptTail(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var calls atomic.Int32
	done := make(chan struct{})
	close(done)
	workspace, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "fork source")
	const label = "Read version evidence"
	delegate := chat.ToolCall{
		ID: "catalog_child", Name: "delegate_task",
		Arguments: `{"summary":"Read version evidence","instructions":"Read the fixture"}`,
	}
	model := siblingRestartScript{
		delegations:     []chat.Part{chat.NewToolCallPart(delegate)},
		expectedResults: []string{delegate.ID}, releaseA: done, calls: &calls,
	}
	host, api, _ := openProtocolRuntime(t, model)

	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		Title: "Delegated failure", WorkspaceID: testWorkspaceID(t, api, workspace),
	}})
	if err != nil {
		t.Fatal(err)
	}
	change := protocol.SetSessionDefaultsRequest{
		SessionID: session.ID, Version: session.Defaults.Version, MaxModelCalls: protocol.Set(int64(1)),
	}
	setLimit := func() *protocol.SessionDefaults {
		result := host.Endpoint().Invoke(ctx, delivery.SessionsSetDefaults, change, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("catalog-child-limit")})
		saved, err := result.Response[*protocol.SessionDefaults](string(delivery.SessionsSetDefaults))
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	saved := setLimit()
	if saved.MaxModelCalls != 1 || saved.Version == session.Defaults.Version || saved.Version != setLimit().Version {
		t.Fatalf("default budget was not committed once: %+v", saved)
	}
	stream := observeBefore(t, ctx, api, session.ID)
	result := host.Endpoint().Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(&stream.view.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Delegate the work."}},
	}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("catalog-child-failure")})
	ack, err := result.Response[*protocol.Started](string(delivery.RunsStart))
	if err != nil {
		t.Fatal(err)
	}
	stream.rootID = ack.RunID
	awaitBoundary(t, stream, "delegated budget failure")

	page, err := api.query[*protocol.Page[protocol.SessionCard]](ctx, "sessions.list", protocol.ListSessionsRequest{IDPrefix: session.ID, HasFailedChild: new(true)})
	if err != nil || len(page.Data) != 1 || !page.Data[0].HasFailedChild || page.Data[0].LastRootID() != ack.RunID {
		t.Fatalf("sessions with a failed child = %+v, %v; want this one", page, err)
	}
	clean, err := api.query[*protocol.Page[protocol.SessionCard]](ctx, "sessions.list", protocol.ListSessionsRequest{IDPrefix: session.ID, HasFailedChild: new(false)})
	if err != nil || len(clean.Data) != 0 {
		t.Fatalf("session with a delegated failure passed the no-failure filter: %+v, %v", clean, err)
	}
	failedChild := func(t *testing.T, id string) protocol.Run {
		t.Helper()
		children, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: id, IncludeChildren: true})
		if err != nil {
			t.Fatal(err)
		}
		var failed []protocol.Run
		for _, run := range children.Data {
			if run.ParentRunID != "" && run.Outcome != nil && run.Outcome.Kind == runoutcome.Failed {
				failed = append(failed, run)
			}
		}
		if len(failed) != 1 {
			t.Fatalf("child failures: %+v", failed)
		}
		child := failed[0]
		if child.TaskLabel != label {
			t.Fatalf("failed child lost label: %+v", child)
		}
		launch, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{SessionKey: child.Key(), RunID: child.ParentRunID, Order: protocol.ItemOrderAsc})
		if err != nil || !slices.ContainsFunc(launch.Data, func(item protocol.Item) bool {
			var args map[string]any
			return item.ID == child.SpawnedByItemID && item.Body.Tool != nil && json.Unmarshal(item.Body.Arguments, &args) == nil && args["summary"] == label
		}) {
			t.Fatalf("lost launch label for child %q: %+v %v", child.ID, launch, err)
		}
		return child
	}
	failure := failedChild(t, session.ID)
	if failure.RootRunID != ack.RunID {
		t.Fatalf("failure belongs to another tree: %+v", failure)
	}
	snapshot, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{
		SessionID: session.ID, IncludeChildren: new(true),
		ItemReadWindow: protocol.ItemReadWindow{ItemBytes: new(1)},
	})
	if err != nil || snapshot.Items.NextCursor == "" || !snapshot.Info.HasFailedChild || snapshot.Info.LastRootID() != failure.RootRunID {
		t.Fatalf("the bounded snapshot lost the catalog failure: %+v, %v", snapshot, err)
	}
	items, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{SessionKey: ack.SessionKey, RunID: ack.RunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(items.Data, func(item protocol.Item) bool {
		return item.ID == failure.SpawnedByItemID && slices.Contains(item.Body.ChildIDs, failure.ID)
	}) {
		t.Fatalf("the launch Item lost its child before the first model call: %+v", items.Data)
	}
	trajectory, err := api.query[*protocol.Page[protocol.Trace]](ctx, "trajectory.list", protocol.ListTrajectoryRequest{SessionKey: ack.SessionKey, RunID: ack.RunID, IncludeChildren: true, Kind: "run"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(trajectory.Data, func(value protocol.Trace) bool {
		return value.RunID == failure.ID && value.SessionID == failure.SessionID && value.OccurredAt.Equal(failure.CreatedAt)
	}) {
		t.Fatalf("trajectory lost failed child %q", failure.ID)
	}
	observed, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: ack.SessionKey, RunID: failure.ID})
	if err != nil || !reflect.DeepEqual(observed.Run, failure) {
		t.Fatalf("child evidence diverged: %+v, %v", observed, err)
	}
	for _, position := range []protocol.BoundaryPosition{protocol.BoundaryBefore, protocol.BoundaryThrough} {
		proposal := historyProposal(t, host.Endpoint(), session.ID, failure.ID, protocol.HistoryFork)
		proposal.Boundary.Position = position
		if _, err := api.query[*protocol.HistoryPreview](ctx, "history.preview", proposal); !errors.Is(err, protocol.ErrBoundaryInvalid) {
			t.Fatalf("fork %s child %q: %v", position, failure.ID, err)
		}
	}
	for _, tc := range []struct {
		name string
		task bool
	}{{"session", false}, {"worktree", true}} {
		t.Run(tc.name, func(t *testing.T) {
			preview := reviewFork(t, host.Endpoint(), session.ID, "", "", tc.task)
			result, err := host.Endpoint().Invoke(ctx, delivery.Name("history.fork"), protocol.Confirmation{Preview: preview.Preview}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("fork-child-failure-" + t.Name())}).Response[*protocol.Forked]("history.fork")
			if err != nil {
				t.Fatal(err)
			}
			fork := &result.Session
			savedFork, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: fork.ID})
			if err != nil || !savedFork.HasFailedChild || savedFork.LastRoot == nil || !savedFork.LastRoot.Inherited || savedFork.Session != *fork {
				t.Fatalf("forked session and receipt differ: %+v %+v %v", fork, savedFork, err)
			}
			child := failedChild(t, fork.ID)
			if child.ID == failure.ID || child.RootRunID == failure.RootRunID || child.RootRunID != savedFork.LastRootID() {
				t.Fatalf("forked tree lost the remapped child failure: %+v", child)
			}
		})
	}
	archive, err := api.exportArchive(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := restoreArchive(ctx, host.Endpoint(), *archive)
	if err != nil {
		t.Fatal(err)
	}
	restored := failedChild(t, imported.Session.ID)
	if restored.HistoryID == failure.HistoryID || restored.HistoryID != imported.Session.HistoryID {
		t.Fatalf("restored child references the wrong history: %+v, imported %+v", restored, imported.Session)
	}
	originalOrdinal, err := strconv.ParseInt(failure.Ordinal, 10, 64)
	if err != nil || originalOrdinal <= 0 {
		t.Fatalf("invalid child position %q", failure.Ordinal)
	}
	restoredOrdinal, err := strconv.ParseInt(restored.Ordinal, 10, 64)
	if err != nil || restoredOrdinal <= originalOrdinal {
		t.Fatalf("restored child position %q must follow the original %q", restored.Ordinal, failure.Ordinal)
	}
	expected := failure
	expected.HistoryID = imported.Session.HistoryID
	expected.Ordinal = restored.Ordinal
	if !reflect.DeepEqual(restored, expected) {
		t.Errorf("import lost the original child failure: %+v, want %+v", restored, expected)
	}
	if len(snapshot.Items.Data) != 1 || snapshot.Items.Data[0].Body.Type != protocol.BodyDeferred || snapshot.Items.Data[0].Body.Content == nil {
		t.Fatalf("bounded view did not provide a recoverable item: %+v", snapshot.Items)
	}
	if restored.Outcome == nil || restored.Outcome.Problem == nil || restored.Outcome.Problem.Code != protocol.ProblemModelCallLimit {
		t.Fatalf("import lost budget failure: %+v", restored)
	}
}
