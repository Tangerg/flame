package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"iter"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runevent"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestProtocolContinuesWaitingTreeBesideCompletedSiblingAfterRestart(t *testing.T) {
	waitingArguments, err := json.Marshal(map[string]string{
		"summary": strings.Repeat("界", 80), "instructions": "\nwaiting sibling A\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	waiting := chat.ToolCall{ID: "delegate_a", Name: "delegate_task", Arguments: string(waitingArguments)}
	completed := chat.ToolCall{ID: "delegate_b", Name: "delegate_task", Arguments: `{"summary":"B","instructions":"completed sibling B"}`}
	separator := chat.ToolCall{ID: "read_between_batches", Name: "get_goal", Arguments: `{}`}
	for _, test := range []struct {
		name         string
		calls        []chat.ToolCall
		cancelTarget string
	}{
		{name: "cancel root after a partial round", calls: []chat.ToolCall{waiting, completed}, cancelTarget: "root"},
		{name: "answer with completed successor", calls: []chat.ToolCall{waiting, completed}},
		{name: "answer with completed predecessor", calls: []chat.ToolCall{completed, waiting}},
		{name: "answer with completed earlier batch", calls: []chat.ToolCall{completed, separator, waiting}},
		{name: "cancel with completed earlier batch", calls: []chat.ToolCall{completed, separator, waiting}, cancelTarget: "child"},
		{name: "cancel with completed successor", calls: []chat.ToolCall{waiting, completed}, cancelTarget: "child"},
		{name: "cancel with completed predecessor", calls: []chat.ToolCall{completed, waiting}, cancelTarget: "child"},
	} {
		t.Run(test.name, func(t *testing.T) { testProtocolSiblingRestart(t, test.calls, test.cancelTarget) })
	}
}

func testProtocolSiblingRestart(t *testing.T, delegateCalls []chat.ToolCall, cancelTarget string) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	releaseA := make(chan struct{})
	var calls atomic.Int32
	expectedResults := make([]string, len(delegateCalls))
	parts := make([]chat.Part, len(delegateCalls))
	for index, call := range delegateCalls {
		expectedResults[index] = call.ID
		parts[index] = chat.NewToolCallPart(call)
	}
	model := delegateRestartModel{chat.ModelFunc(siblingRestartScript{
		delegations: parts, expectedResults: expectedResults, releaseA: releaseA, calls: &calls,
	}.Call)}
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ProtocolVersion: new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		},
	})
	first, api, _ := openProtocolRuntime(t, model)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "sibling restart",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "delegate both siblings"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	bCompleted := make(chan string, 1)
	initialDone := collectRunEvents(reportCompletedChildren(events, started.RunID, bCompleted))
	var bRunID string
	select {
	case bRunID = <-bCompleted:
	case observed := <-initialDone:
		snapshot, readErr := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
		var state []byte
		if snapshot != nil {
			state, _ = json.Marshal(snapshot.Runs)
		}
		t.Fatalf("tree stopped before sibling B completed after %d model calls: runs=%s, stream error=%v, snapshot error=%v", calls.Load(), state, observed.err, readErr)
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("completed sibling B was held behind running sibling A")
	}
	close(releaseA)
	waitForRunEvents(t, initialDone, "waiting sibling A")
	bBefore, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: bRunID})
	if err != nil {
		t.Fatal(err)
	}
	if bBefore.Status != protocol.RunStatusFinished || bBefore.Outcome == nil || bBefore.Outcome.Type != runoutcome.Completed {
		t.Fatalf("sibling B before restart = %+v", bBefore)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	_, api, _ = openProtocolRuntime(t, model)
	pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("restarted tree lost sibling A's question: %+v", pending)
	}
	wantCalls := int32(5)
	canceledRunID := ""
	switch cancelTarget {
	case "root":
		if _, err := api.CancelRun(ctx, protocol.CancelRunRequest{RunID: started.RunID, Reason: "stop the tree"}); err != nil {
			t.Fatal(err)
		}
		archive, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
		if err != nil {
			t.Fatal(err)
		}
		assertPartialRoundAfterCancellation(t, archive.Artifact, expectedResults)
		canceledRunID = pending.Data[0].Interrupts[0].RunID
		wantCalls = 3
	case "child":
		canceledRunID = pending.Data[0].Interrupts[0].RunID
		if _, err := api.CancelRun(ctx, protocol.CancelRunRequest{RunID: canceledRunID, Reason: "skip sibling A"}); err != nil {
			t.Fatal(err)
		}
		waitForProtocolRunTerminal(t, ctx, api, started.RunID)
		wantCalls = 4
	case "":
		_, resumedEvents, err := api.ResumeRun(ctx, protocol.ResumeRunRequest{
			RunID: started.RunID,
			Responses: []protocol.InterruptResponse{{
				ItemID:   pending.Data[0].Interrupts[0].ItemID,
				Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Yes"}}},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range waitForRunEvents(t, collectRunEvents(resumedEvents), "resumed sibling tree") {
			if event.RunID == bRunID {
				t.Fatalf("completed sibling B emitted a new event after restart: %+v", event)
			}
		}
	default:
		t.Fatalf("unknown cancellation target %q", cancelTarget)
	}
	finished, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: session.ID, IncludeDescendants: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(finished.Data) != 3 {
		t.Fatalf("restored tree has %d Runs, want 3", len(finished.Data))
	}
	for _, value := range finished.Data {
		wantOutcome := runoutcome.Completed
		if value.ID == canceledRunID || (cancelTarget == "root" && value.ID == started.RunID) {
			wantOutcome = runoutcome.Canceled
		}
		if value.Status != protocol.RunStatusFinished || value.Outcome == nil || value.Outcome.Type != wantOutcome {
			diagnostic, _ := json.Marshal(value)
			t.Fatalf("restored Run did not finish as %s: %s", wantOutcome, diagnostic)
		}
	}
	if calls.Load() != wantCalls {
		t.Fatalf("restored tree made %d provider calls, want %d", calls.Load(), wantCalls)
	}
	bAfter, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: bRunID})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bBefore, bAfter) {
		t.Fatalf("completed sibling changed across restart: before=%+v after=%+v", bBefore, bAfter)
	}
	pending, err = api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 0 {
		t.Fatalf("completed tree still has pending input: %+v, %v", pending, err)
	}
}

func assertPartialRoundAfterCancellation(t *testing.T, artifact *protocol.SessionArtifact, expected []string) {
	t.Helper()
	var results []chat.ToolResult
	for _, raw := range artifact.Messages {
		var message chat.Message
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatal(err)
		}
		for _, part := range message.Parts {
			if part.ToolResult != nil {
				results = append(results, *part.ToolResult)
			}
		}
	}
	if len(results) != 2 || results[0].ID != expected[0] || !results[0].IsError || results[1].ID != expected[1] || results[1].IsError {
		t.Fatalf("root cancellation lost or duplicated the ordered Tool results: %+v", results)
	}
	text, _ := results[1].Output.Text()
	if !strings.Contains(text, "sibling B completed") {
		t.Fatalf("root cancellation replaced the completed sibling's result: %q", text)
	}
}

func waitForProtocolRunTerminal(t *testing.T, ctx context.Context, api *delivery.Handler, runID string) *protocol.RunRef {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{protocol.TopicRunsChanged}})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	for {
		value, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		if value.Status == protocol.RunStatusFinished {
			return value
		}
		if _, err, ok := next(); !ok || err != nil {
			t.Fatalf("Run %s did not finish before observation ended: %v (last status %s)", runID, err, value.Status)
		}
	}
}

// siblingRestartScript is the parent and child model of the sibling restart
// scenario: the parent delegates both siblings, A asks a question once the test
// releases it, B completes at once, and the parent continues only with both
// ordered tool results.
type siblingRestartScript struct {
	delegations     []chat.Part
	expectedResults []string
	releaseA        <-chan struct{}
	calls           *atomic.Int32
}

type siblingTranscript struct {
	hasResult, waitingChild, completedChild bool
	resultIDs                               []string
}

func readSiblingTranscript(request *chat.Request) siblingTranscript {
	var seen siblingTranscript
	for _, message := range request.Messages {
		seen.hasResult = seen.hasResult || message.Role == chat.RoleTool
		for _, part := range message.Parts {
			if part.ToolResult != nil {
				seen.resultIDs = append(seen.resultIDs, part.ToolResult.ID)
			}
		}
		if message.Role == chat.RoleUser {
			seen.waitingChild = seen.waitingChild || strings.Contains(message.Text(), "waiting sibling A")
			seen.completedChild = seen.completedChild || strings.Contains(message.Text(), "completed sibling B")
		}
	}
	return seen
}

func (s siblingRestartScript) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	s.calls.Add(1)
	message, finish, err := s.reply(ctx, readSiblingTranscript(request))
	if err != nil {
		return nil, err
	}
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: finish}, &chat.ResponseMetadata{
		Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
	})
}

func (s siblingRestartScript) reply(ctx context.Context, seen siblingTranscript) (chat.Message, chat.FinishReason, error) {
	switch {
	case seen.hasResult:
		if !seen.waitingChild && !seen.completedChild && !slices.Equal(seen.resultIDs, s.expectedResults) {
			return chat.Message{}, "", fmt.Errorf("continued parent received tool results %v in place of both ordered siblings", seen.resultIDs)
		}
		return chat.NewAssistantMessage(chat.NewTextPart("continued")), chat.FinishReasonStop, nil
	case seen.waitingChild:
		select {
		case <-s.releaseA:
		case <-ctx.Done():
			return chat.Message{}, "", ctx.Err()
		}
		return chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
			ID: "ask_a", Name: "ask_user", Arguments: `{"questions":[{"question":"Continue sibling A?"}]}`,
		})), chat.FinishReasonToolCalls, nil
	case seen.completedChild:
		return chat.NewAssistantMessage(chat.NewTextPart("sibling B completed")), chat.FinishReasonStop, nil
	default:
		return chat.NewAssistantMessage(s.delegations...), chat.FinishReasonToolCalls, nil
	}
}

// reportCompletedChildren forwards a run stream and reports each child run of
// root whose segment finishes completed.
func reportCompletedChildren(events iter.Seq2[protocol.RunEvent, error], root string, completed chan<- string) iter.Seq2[protocol.RunEvent, error] {
	return func(yield func(protocol.RunEvent, error) bool) {
		for event, err := range events {
			if err == nil && completedChild(event, root) {
				completed <- event.RunID
			}
			if !yield(event, err) {
				return
			}
		}
	}
}

func completedChild(event protocol.RunEvent, root string) bool {
	return event.RunID != root && event.Event.Type == runevent.SegmentFinished &&
		event.Event.Run.Outcome != nil && event.Event.Run.Outcome.Type == runoutcome.Completed
}

type delegateRestartModel struct{ chat.Model }

func (m delegateRestartModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(m.Call(ctx, request))
}

func waitingSiblingModel() chat.Model {
	first := chat.ToolCall{ID: "delegate_a", Name: "delegate_task", Arguments: `{"summary":"A","instructions":"waiting sibling A"}`}
	second := chat.ToolCall{ID: "delegate_b", Name: "delegate_task", Arguments: `{"summary":"B","instructions":"waiting sibling B"}`}
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		var hasResult, childA, childB bool
		for _, message := range request.Messages {
			hasResult = hasResult || message.Role == chat.RoleTool
			if message.Role == chat.RoleUser {
				childA = childA || strings.Contains(message.Text(), "waiting sibling A")
				childB = childB || strings.Contains(message.Text(), "waiting sibling B")
			}
		}
		message := chat.NewAssistantMessage(chat.NewTextPart("continued"))
		finish := chat.FinishReasonStop
		switch {
		case hasResult:
		case childA || childB:
			question, callID := "Continue sibling A?", "ask_a"
			if childB {
				question, callID = "Continue sibling B?", "ask_b"
			}
			message = chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
				ID: callID, Name: "ask_user",
				Arguments: `{"questions":[{"question":"` + question + `"}]}`,
			}))
			finish = chat.FinishReasonToolCalls
		default:
			message = chat.NewAssistantMessage(
				chat.NewToolCallPart(first), chat.NewToolCallPart(second),
			)
			finish = chat.FinishReasonToolCalls
		}
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: finish}, &chat.ResponseMetadata{
			Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
		})
	})}
	return model
}

func TestProtocolCancelsOneWaitingSiblingAndAnswersTheOther(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := waitingSiblingModel()
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ProtocolVersion: new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		},
	})
	_, api, _ := openProtocolRuntime(t, model)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "waiting siblings",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "delegate both siblings"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	openingEvents := waitForRunEvents(t, collectRunEvents(events), "first waiting sibling")
	pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pending.Data) != 1 || len(pending.Data[0].Interrupts) == 0 {
		for _, event := range openingEvents {
			if event.Event.Type == runevent.SegmentFinished {
				encoded, _ := json.Marshal(event.Event.Run.Outcome)
				t.Logf("run %s outcome: %s", event.RunID, encoded)
			}
		}
		t.Fatalf("waiting sibling barrier = %+v", pending)
	}
	canceledRunID := pending.Data[0].Interrupts[0].RunID
	if _, err := api.CancelRun(ctx, protocol.CancelRunRequest{
		RunID: canceledRunID, Reason: "skip one sibling",
	}); err != nil {
		t.Fatal(err)
	}
	survivor := awaitSurvivingSibling(t, ctx, api, started.RunID, canceledRunID)
	_, resumed, err := api.ResumeRun(ctx, protocol.ResumeRunRequest{
		RunID: started.RunID,
		Responses: []protocol.InterruptResponse{{
			ItemID:   survivor.ItemID,
			Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Yes"}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(resumed), "answered surviving sibling")
	waitForProtocolRunTerminal(t, ctx, api, started.RunID)
	finished, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: session.ID, IncludeDescendants: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(finished.Data) != 3 {
		t.Fatalf("waiting sibling tree has %d Runs, want 3", len(finished.Data))
	}
	for _, value := range finished.Data {
		want := runoutcome.Completed
		if value.ID == canceledRunID {
			want = runoutcome.Canceled
		}
		if value.Status != protocol.RunStatusFinished || value.Outcome == nil || value.Outcome.Type != want {
			diagnostic, _ := json.Marshal(value)
			t.Fatalf("Run did not finish as %s: %s", want, diagnostic)
		}
	}
}
