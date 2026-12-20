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

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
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
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		},
	})
	first, api, _ := openProtocolRuntime(t, model)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "sibling restart",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both siblings"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bRunID := awaitRuntimeState(t, ctx, api, protocol.TopicRunsChanged, "sibling B to finish while sibling A is held", func(ctx context.Context) (string, error) {
		page, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: session.ID, RootRunID: started.RunID, IncludeChildren: true})
		if err != nil {
			return "", err
		}
		for _, run := range page.Data {
			if run.ParentRunID == started.RunID && run.Outcome != nil && run.Outcome.Kind == runoutcome.Completed {
				return run.ID, nil
			}
		}
		return "", nil
	}, func(id string) bool { return id != "" })
	close(releaseA)
	awaitBoundary(t, events, "waiting sibling A")
	bBefore, err := api.GetRun(ctx, getRunRequest(t, api, bRunID))
	if err != nil {
		t.Fatal(err)
	}
	if bBefore.CallsUsed != 1 || bBefore.Run.Status != protocol.RunStatusFinished || bBefore.Run.Outcome == nil || bBefore.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("sibling B before restart = %+v", bBefore)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	_, api, _ = openProtocolRuntime(t, model)
	pending, err := api.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pending.Data) != 1 {
		t.Fatalf("restarted tree lost sibling A's question: %+v", pending)
	}
	wantCalls := int32(5)
	canceledRunID := ""
	switch cancelTarget {
	case "root":
		if _, err := api.CancelRun(ctx, cancelRequest(t, api, started.RunID, "stop the tree")); err != nil {
			t.Fatal(err)
		}
		archive, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
		if err != nil {
			t.Fatal(err)
		}
		assertPartialRoundAfterCancellation(t, archive.Artifact, expectedResults)
		canceledRunID = pending.Data[0].RunID
		wantCalls = 3
	case "child":
		canceledRunID = pending.Data[0].RunID
		if _, err := api.CancelRun(ctx, cancelRequest(t, api, canceledRunID, "skip sibling A")); err != nil {
			t.Fatal(err)
		}
		waitForProtocolRunTerminal(t, ctx, api, started.RunID)
		wantCalls = 4
	case "":
		_, resumedEvents, err := api.respondObserved(ctx, replyTo(pending.Data[0], "Yes"))
		if err != nil {
			t.Fatal(err)
		}
		after := awaitBoundary(t, resumedEvents, "resumed sibling tree")
		answers := func(items []protocol.Item) []protocol.Item {
			var out []protocol.Item
			for _, item := range items {
				if item.RunID == bRunID {
					out = append(out, item)
				}
			}
			return out
		}
		before := answers(resumedEvents.view.Items.Data)
		if len(before) == 0 || !reflect.DeepEqual(before, answers(after.Items)) {
			t.Fatalf("resuming sibling A changed completed sibling B: %+v", after.Items)
		}
	default:
		t.Fatalf("unknown cancellation target %q", cancelTarget)
	}
	finished, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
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
		if value.Status != protocol.RunStatusFinished || value.Outcome == nil || value.Outcome.Kind != wantOutcome {
			diagnostic, _ := json.Marshal(value)
			t.Fatalf("restored Run did not finish as %s: %s", wantOutcome, diagnostic)
		}
	}
	if calls.Load() != wantCalls {
		t.Fatalf("restored tree made %d provider calls, want %d", calls.Load(), wantCalls)
	}
	bAfter, err := api.GetRun(ctx, getRunRequest(t, api, bRunID))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bBefore, bAfter) {
		t.Fatalf("completed sibling changed across restart: before=%+v after=%+v", bBefore, bAfter)
	}
	pending, err = api.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 0 {
		t.Fatalf("completed tree still has pending input: %+v, %v", pending, err)
	}
}

func assertPartialRoundAfterCancellation(t *testing.T, artifact *protocol.SessionArtifact, expected []string) {
	t.Helper()
	results := archivedToolResults(t, artifact)
	if len(results) != 2 || results[0].ID != expected[0] || !results[0].IsError || results[1].ID != expected[1] || results[1].IsError {
		t.Fatalf("root cancellation lost or duplicated the ordered Tool results: %+v", results)
	}
	text, _ := results[1].Output.Text()
	if !strings.Contains(text, "sibling B completed") {
		t.Fatalf("root cancellation replaced the completed sibling's result: %q", text)
	}
}

func archivedToolResults(t *testing.T, artifact *protocol.SessionArtifact) []chat.ToolResult {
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
	return results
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
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		},
	})
	_, api, _ := openProtocolRuntime(t, model)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "waiting siblings",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both siblings"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	openingEvents := awaitBoundary(t, events, "first waiting sibling")
	pending, err := api.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pending.Data) != 2 || openingEvents.Requests == nil || len(openingEvents.Requests.Data) != 2 {
		t.Fatalf("waiting sibling barrier = %+v, change=%+v", pending, openingEvents.Requests)
	}
	canceledRunID := pending.Data[0].RunID
	if _, err := api.CancelRun(ctx, cancelRequest(t, api, canceledRunID, "skip one sibling")); err != nil {
		t.Fatal(err)
	}
	survivor := awaitSurvivingSibling(t, ctx, api, started.RunID, canceledRunID)
	_, resumed, err := api.respondObserved(ctx, replyTo(survivor, "Yes"))
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, resumed, "answered surviving sibling")
	waitForProtocolRunTerminal(t, ctx, api, started.RunID)
	finished, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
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
		if value.Status != protocol.RunStatusFinished || value.Outcome == nil || value.Outcome.Kind != want {
			diagnostic, _ := json.Marshal(value)
			t.Fatalf("Run did not finish as %s: %s", want, diagnostic)
		}
	}
}
