package bootstrap

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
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
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() { _ = host.Close() })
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
	host, api = openProtocolRuntime(t, model)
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
	if got := calls.Load(); got != limit {
		t.Fatalf("provider calls across the entire execution = %d, want %d", got, limit)
	}
	saved, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.ImportSession(ctx, protocol.ImportSessionRequest{Artifact: *saved.Artifact}); err != nil {
		t.Fatal(err)
	}
	retained, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: ack.RunID})
	if err != nil || retained.MaxModelCalls != limit || retained.Outcome == nil ||
		retained.Outcome.Error == nil || retained.Outcome.Error.Type != protocol.ProblemModelCallLimit {
		t.Fatalf("portable history lost the original limit or refusal: %+v, %v", retained, err)
	}
}
