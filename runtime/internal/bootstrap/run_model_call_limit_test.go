package bootstrap

import (
	"errors"
	"fmt"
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
		ProtocolVersion: new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		},
	}
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Run budget", Workspace: &protocol.WorkspaceRef{Path: home}})
	if err != nil {
		t.Fatal(err)
	}
	start := func(input []byte) protocol.OperationResult {
		return host.Endpoint().InvokeWire(t.Context(), delivery.RunsStart, input, protocol.CallMetadata{
			RequestMeta: meta, IdempotencyKey: "budgeted-opening",
		})
	}
	startInput := func(limit int) []byte {
		return fmt.Appendf(nil, `{"sessionId":%q,"input":[{"type":"text","text":"Delegate the work"}],"maxModelCalls":%d}`, session.ID, limit)
	}
	if invalid := start(startInput(0)); !errors.Is(invalid.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("zero budget was admitted: %v", invalid.Failure)
	}
	ack, stream, err := start(startInput(limit)).Stream[*protocol.StartRunResponse, protocol.RunEvent](string(delivery.RunsStart))
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(stream), "budgeted child question")
	if got := calls.Load(); got != 2 {
		t.Fatalf("provider calls before restart = %d, want 2", got)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	host, api, _ = openProtocolRuntime(t, model)
	replay, err := start(startInput(limit)).Response[*protocol.StartRunResponse](string(delivery.RunsStart))
	if err != nil || *replay != *ack {
		t.Fatalf("retried start changed the accepted Run: %+v, %v", replay, err)
	}
	if changed := start(startInput(limit + 1)); !errors.Is(changed.Failure, protocol.ErrIdempotencyConflict) {
		t.Fatalf("retry changed the accepted Run's budget: %v", changed.Failure)
	}
	interrupts, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: ack.RunID})
	if err != nil || len(interrupts.Data) != 1 || len(interrupts.Data[0].Interrupts) != 1 {
		t.Fatalf("reopened tree lost the child question: %+v, %v", interrupts, err)
	}
	question := interrupts.Data[0].Interrupts[0]
	resume := func() protocol.OperationResult {
		return host.Endpoint().Invoke(t.Context(), delivery.RunsResume, protocol.ResumeRunRequest{
			RunID: ack.RunID, Responses: []protocol.InterruptResponse{{
				ItemID:   question.ItemID,
				Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Yes"}}},
			}},
		}, protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: "budgeted-resume"})
	}
	resumed, stream, err := resume().Stream[*protocol.ResumeRunResponse, protocol.RunEvent](string(delivery.RunsResume))
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(stream), "budget exhaustion")
	again, err := resume().Response[*protocol.ResumeRunResponse](string(delivery.RunsResume))
	if err != nil || again.RunID != resumed.RunID || again.SegmentID != resumed.SegmentID {
		t.Fatalf("retry replaced the accepted continuation: %+v, %v", again, err)
	}
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: ack.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Failed || finished.Outcome.Error == nil {
		t.Fatalf("root did not stop with a definite failure: %+v", finished.Outcome)
	}
	if finished.Outcome.Error.Type != protocol.ProblemModelCallLimit || finished.MaxModelCalls != limit || finished.Metrics.Steps != 1 {
		t.Fatalf("root limit = %d, steps = %d, failure = %+v", finished.MaxModelCalls, finished.Metrics.Steps, finished.Outcome.Error)
	}
	childRun, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: question.RunID})
	if err != nil || childRun.Outcome == nil || childRun.Outcome.Type != runoutcome.Completed || childRun.Metrics.Steps != 2 {
		t.Fatalf("child could not use the remaining original budget: %+v, %v", childRun, err)
	}
	catalog, err := api.GetSession(ctx, session.ID)
	if err != nil || len(catalog.ChildFailures) != 0 {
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
	retained, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: ack.RunID})
	if err != nil || retained.MaxModelCalls != limit || retained.Outcome == nil ||
		retained.Outcome.Error == nil || retained.Outcome.Error.Type != protocol.ProblemModelCallLimit {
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
		ProtocolVersion: new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{
			Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
		},
	}
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Title: "Delegated failure", Workspace: &protocol.WorkspaceRef{Path: workspace},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := host.Endpoint().Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Delegate the work."}},
		MaxModelCalls: new(int64(1)),
	}, protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: "catalog-child-failure"})
	ack, stream, err := result.Stream[*protocol.StartRunResponse, protocol.RunEvent](string(delivery.RunsStart))
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(stream), "delegated budget failure")

	page, err := api.ListSessions(ctx, protocol.ListSessionsRequest{IDPrefix: session.ID})
	if err != nil || len(page.Data) != 1 || len(page.Data[0].ChildFailures) != 1 {
		t.Fatalf("expected one child failure in the Session catalog: %+v, %v", page, err)
	}
	failure := page.Data[0].ChildFailures[0]
	if failure.RootRunID != ack.RunID || failure.TaskLabel != label || failure.Type != runoutcome.Failed {
		t.Fatalf("catalog lost child identity or label: %+v", failure)
	}
	snapshot, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{
		SessionID: session.ID, IncludeDescendants: true,
		ItemReadWindow: protocol.ItemReadWindow{ItemByteLimit: new(1)},
	})
	if err != nil || snapshot.BeforeItems == "" || len(snapshot.Session.ChildFailures) != 1 ||
		snapshot.Session.ChildFailures[0] != failure {
		t.Fatalf("the bounded snapshot lost the catalog failure: %+v, %v", snapshot, err)
	}
	items, err := api.ListItems(ctx, protocol.ListItemsRequest{
		Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: ack.RunID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(items.Runs, func(run protocol.RunRef) bool { return run.ID == failure.RunID }) {
		t.Fatalf("the launch Item lost its child before the first model call: %+v", items.Runs)
	}
	trajectory, err := api.ExportTrajectory(ctx, protocol.ExportTrajectoryRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(trajectory.Trajectory.Session.ChildFailures, page.Data[0].ChildFailures) {
		t.Errorf("trajectory Session failures = %+v, want %+v", trajectory.Trajectory.Session.ChildFailures, failure)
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
			fork, err := host.Endpoint().Invoke(ctx, delivery.Name("sessions.fork"), protocol.ForkSessionRequest{
				SessionID: session.ID, Worktree: tc.worktree,
			}, protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: "fork-child-failure-" + t.Name()}).Response[*protocol.Session]("sessions.fork")
			if err != nil {
				t.Fatal(err)
			}
			savedFork, err := api.GetSession(ctx, fork.ID)
			if err != nil || len(savedFork.ChildFailures) != 1 || savedFork.ChildFailures[0].RunID == failure.RunID ||
				savedFork.ChildFailures[0].RootRunID == failure.RootRunID || savedFork.ChildFailures[0].TaskLabel != label {
				t.Fatalf("forked history lost the remapped child failure: %+v, %v", savedFork, err)
			}
			if !slices.Equal(fork.ChildFailures, savedFork.ChildFailures) {
				t.Errorf("fork receipt failures = %+v, want %+v", fork.ChildFailures, savedFork.ChildFailures)
			}
		})
	}
	archive, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	imported, err := callSessionImport(ctx, host.Endpoint(), *archive.Artifact)
	if err != nil || !slices.Equal(imported.Session.ChildFailures, page.Data[0].ChildFailures) {
		t.Errorf("import receipt lost the original child failure: %+v, %v", imported, err)
	}
	for _, run := range snapshot.Runs {
		if run.ID == failure.RunID && run.Outcome != nil && run.Outcome.Error != nil &&
			run.Outcome.Error.Type == protocol.ProblemModelCallLimit {
			return
		}
	}
	t.Fatalf("the bounded snapshot could not open the recorded child failure: %+v", snapshot.Runs)
}
