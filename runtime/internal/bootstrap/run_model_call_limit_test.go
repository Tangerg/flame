package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestRunModelCallLimitFollowsOriginalTreeAcrossRestart(t *testing.T) {
	const limit = 3
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var calls atomic.Int32
	child := chat.ToolCall{ID: "delegate_budget", Name: "delegate_task", Arguments: `{"summary":"Budgeted child","instructions":"waiting sibling A"}`}
	proceed := make(chan struct{})
	close(proceed)
	model := delegateRestartModel{chat.ModelFunc(siblingRestartScript{
		delegations: []chat.Part{chat.NewToolCallPart(child)}, expectedResults: []string{child.ID},
		releaseA: proceed, calls: &calls,
	}.Call)}
	host, api, _ := openProtocolRuntime(t, model)
	meta := protocol.RequestMeta{
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		},
	}
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Run budget", WorkspaceID: testWorkspaceID(t, api, home)})
	if err != nil {
		t.Fatal(err)
	}
	start := func(input []byte) protocol.OperationResult {
		return host.Endpoint().InvokeWire(t.Context(), delivery.RunsStart, input, protocol.CallMetadata{
			RequestMeta: meta, IdempotencyKey: "budgeted-opening",
		})
	}
	startInput := func(limit int) []byte {
		t.Helper()
		data, err := json.Marshal(protocol.StartRunRequest{Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Delegate the work"}}, Options: &protocol.RunOptions{MaxModelCalls: new(int64(limit))}})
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
	if changed := start(startInput(limit + 1)); !errors.Is(changed.Failure, protocol.ErrIdempotencyConflict) {
		t.Fatalf("retry changed the accepted Run's budget: %v", changed.Failure)
	}
	interrupts, err := api.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: ack.RunID})
	if err != nil || len(interrupts.Data) != 1 {
		t.Fatalf("reopened tree lost the child question: %+v, %v", interrupts, err)
	}
	question := interrupts.Data[0]
	resume := func() protocol.OperationResult {
		return host.Endpoint().Invoke(t.Context(), delivery.RunsRespond, replyTo(question, "Yes"), protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: "budgeted-resume"})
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
	finished, err := api.GetRun(ctx, getRunRequest(t, api, ack.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Failed || finished.Run.Outcome.Problem == nil {
		t.Fatalf("root did not stop with a definite failure: %+v", finished.Run.Outcome)
	}
	if finished.Run.Outcome.Problem.Code != protocol.ProblemModelCallLimit || finished.Options.MaxModelCalls == nil || *finished.Options.MaxModelCalls != limit || finished.CallsUsed != limit || finished.Steps != 1 {
		t.Fatalf("root options = %+v, steps = %d, failure = %+v", finished.Options, finished.Steps, finished.Run.Outcome.Problem)
	}
	childRun, err := api.GetRun(ctx, getRunRequest(t, api, question.RunID))
	if err != nil || childRun.Run.Outcome == nil || childRun.Run.Outcome.Kind != runoutcome.Completed || childRun.Steps != 2 {
		t.Fatalf("child could not use the remaining original budget: %+v, %v", childRun, err)
	}
	catalog, err := api.GetSession(ctx, session.ID)
	if err != nil || catalog.HasFailedChild {
		t.Fatalf("successful child appeared as a failure: %+v, %v", catalog, err)
	}
	if got := calls.Load(); got != limit {
		t.Fatalf("provider calls across the entire execution = %d, want %d", got, limit)
	}
	saved, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := callSessionImport(ctx, host.Endpoint(), *saved.Artifact); err != nil {
		t.Fatal(err)
	}
	retained, err := api.GetRun(ctx, getRunRequest(t, api, ack.RunID))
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
	model := delegateRestartModel{chat.ModelFunc(siblingRestartScript{
		delegations:     []chat.Part{chat.NewToolCallPart(delegate)},
		expectedResults: []string{delegate.ID}, releaseA: done, calls: &calls,
	}.Call)}
	host, api, _ := openProtocolRuntime(t, model)
	meta := protocol.RequestMeta{
		ClientCapabilities: &protocol.ClientCapabilities{
			Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
		},
	}
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Title: "Delegated failure", WorkspaceID: testWorkspaceID(t, api, workspace),
	})
	if err != nil {
		t.Fatal(err)
	}
	change := protocol.SetSessionDefaultsRequest{
		SessionID: session.ID, Version: session.Defaults.Version, MaxModelCalls: protocol.Set(int64(1)),
	}
	setLimit := func() *protocol.SessionDefaults {
		result := host.Endpoint().Invoke(ctx, delivery.SessionsSetDefaults, change, protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: "catalog-child-limit"})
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
	}, protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: "catalog-child-failure"})
	ack, err := result.Response[*protocol.Started](string(delivery.RunsStart))
	if err != nil {
		t.Fatal(err)
	}
	stream.rootID = ack.RunID
	awaitBoundary(t, stream, "delegated budget failure")

	page, err := api.ListSessions(ctx, protocol.ListSessionsRequest{IDPrefix: session.ID, HasFailedChild: new(true)})
	if err != nil || len(page.Data) != 1 || !page.Data[0].HasFailedChild || page.Data[0].LastRootID != ack.RunID {
		t.Fatalf("expected one child failure in the Session catalog: %+v, %v", page, err)
	}
	clean, err := api.ListSessions(ctx, protocol.ListSessionsRequest{IDPrefix: session.ID, HasFailedChild: new(false)})
	if err != nil || len(clean.Data) != 0 {
		t.Fatalf("session with a delegated failure passed the no-failure filter: %+v, %v", clean, err)
	}
	failedChild := func(t *testing.T, id string) protocol.Run {
		t.Helper()
		children, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: id, IncludeChildren: true})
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
		launch, err := api.ListItems(ctx, protocol.ListItemsRequest{SessionKey: child.Key(), RunID: child.ParentRunID, Order: protocol.ItemOrderAsc})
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
	snapshot, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{
		SessionID: session.ID, IncludeChildren: new(true),
		ItemReadWindow: protocol.ItemReadWindow{ItemBytes: new(1)},
	})
	if err != nil || snapshot.Items.NextCursor == "" || !snapshot.Info.HasFailedChild || snapshot.Info.LastRootID != failure.RootRunID {
		t.Fatalf("the bounded snapshot lost the catalog failure: %+v, %v", snapshot, err)
	}
	items, err := api.ListItems(ctx, protocol.ListItemsRequest{SessionKey: ack.SessionKey, RunID: ack.RunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(items.Data, func(item protocol.Item) bool {
		return item.ID == failure.SpawnedByItemID && slices.Contains(item.Body.ChildIDs, failure.ID)
	}) {
		t.Fatalf("the launch Item lost its child before the first model call: %+v", items.Data)
	}
	trajectory, err := api.ExportTrajectory(ctx, protocol.ExportTrajectoryRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(trajectory.Trajectory.Runs, func(value protocol.RunRef) bool {
		return value.ID == failure.ID && value.ParentRunID == failure.ParentRunID && value.SessionID == failure.SessionID && value.RootRunID == failure.RootRunID && value.SpawnedByItemID == failure.SpawnedByItemID && value.Model == failure.Model.Model && value.Provider == failure.Model.Provider && value.Status == failure.Status && value.CreatedAt.Equal(failure.CreatedAt) && value.FinishedAt.Equal(failure.FinishedAt) && reflect.DeepEqual(value.Outcome, failure.Outcome)
	}) {
		t.Fatalf("trajectory lost failed child %q", failure.ID)
	}
	preview, err := api.PreviewSessionFork(ctx, protocol.PreviewSessionForkRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		worktree *protocol.ForkWorktreeConfirmation
	}{{"session", nil}, {"worktree", &preview.Worktree}} {
		t.Run(tc.name, func(t *testing.T) {
			fork, err := host.Endpoint().Invoke(ctx, delivery.Name("history.fork"), protocol.ForkSessionRequest{
				SessionID: session.ID, Worktree: tc.worktree,
			}, protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: "fork-child-failure-" + t.Name()}).Response[*protocol.Session]("history.fork")
			if err != nil {
				t.Fatal(err)
			}
			savedFork, err := api.GetSession(ctx, fork.ID)
			if err != nil || !savedFork.HasFailedChild || savedFork.Session != *fork {
				t.Fatalf("forked session and receipt differ: %+v %+v %v", fork, savedFork, err)
			}
			child := failedChild(t, fork.ID)
			if child.ID == failure.ID || child.RootRunID == failure.RootRunID || child.RootRunID != savedFork.LastRootID {
				t.Fatalf("forked tree lost the remapped child failure: %+v", child)
			}
		})
	}
	archive, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	imported, err := callSessionImport(ctx, host.Endpoint(), *archive.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	restored := failedChild(t, imported.Session.ID)
	if restored.HistoryID == failure.HistoryID || restored.HistoryID != imported.Session.HistoryID {
		t.Fatalf("restored child references the wrong history: %+v, imported %+v", restored, imported.Session)
	}
	expected := failure
	expected.HistoryID = imported.Session.HistoryID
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
