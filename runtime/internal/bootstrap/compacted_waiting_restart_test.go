package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestCompactedRunKeepsItsQuestionAndUsageAcrossRestart(t *testing.T) {
	const questionCallID = "call_question_after_compaction"
	const answer = "Continue using the compacted context."
	const waitingContext = 200
	const resumedContext = 220
	const resumedTokens = 5
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	longRun := &longContextModel{}
	opening := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		_, summaries, _, _ := longRun.Snapshot()
		if summaries == 0 || isCompactionRequest(request) {
			return longRun.Call(ctx, request)
		}
		if !requestContainsText(request, longContextCompactionSummary) {
			return nil, errors.New("provider did not receive the committed summary")
		}
		response := toolCallResponse(chat.ToolCall{
			ID: questionCallID, Name: string(builtin.AskUser),
			Arguments: `{"questions":[{"question":"Continue after compaction?"}]}`,
		})
		return chat.NewResponse(response.Message, response.FinishReason, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: waitingContext, OutputTokens: 10}})
	})}
	first, api, _ := openLongContextRuntime(t, opening)
	activateContinuityCompaction(t, first)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "waiting after compaction",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Compact one long turn, then wait for my answer."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	opened := awaitBoundary(t, events, "compaction and question")
	if summary, found := compactionSummary(opened); !found || summary != longContextCompactionSummary {
		t.Fatalf("compaction summary = %q, found=%t", summary, found)
	}
	readRun := protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID}
	readCalls := protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID}
	readInterrupts := protocol.ListRequestsRequest{RootRunID: started.RunID}
	waiting, err := api.query[*protocol.RunDetail](ctx, "runs.get", readRun)
	if err != nil || waiting.Run.Status != protocol.RunStatusWaiting || waiting.Run.Outcome != nil {
		t.Fatalf("before restart: Run = %+v, error = %v", waiting, err)
	}
	before, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", readCalls)
	mainCalls, summaries, _, _ := longRun.Snapshot()
	wantCalls := mainCalls + 2
	if err != nil || summaries != 1 || len(before.Data) != wantCalls || waiting.Steps != wantCalls || waiting.ContextTokens != fmt.Sprint(waitingContext) || waiting.Usage.Completeness == protocol.UsageUnknown {
		t.Fatalf("before restart: main calls before summary=%d, summaries=%d, model records=%v, metrics=%+v, context=%s, error=%v",
			mainCalls, summaries, before, waiting, waiting.ContextTokens, err)
	}
	pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", readInterrupts)
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("before restart: pending = %+v, error = %v", pending, err)
	}
	question := pending.Data[0]
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	var callsAfterRestart atomic.Int64
	resuming := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		callsAfterRestart.Add(1)
		if !requestContainsText(request, longContextCompactionSummary) {
			return nil, errors.New("resumed request lost the committed summary")
		}
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.Kind != chat.PartToolResult || part.ToolResult.ID != questionCallID {
					continue
				}
				output, text := part.ToolResult.Output.Text()
				if part.ToolResult.IsError || !text || !strings.Contains(output, answer) {
					return nil, errors.New("resumed request lost the accepted answer")
				}
				response := completedTextResponse("continued once after the question")
				return chat.NewResponse(response.Message, response.FinishReason, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: resumedContext, OutputTokens: resumedTokens}})
			}
		}
		return nil, errors.New("resumed request lost the original question result")
	})}
	_, restored, _ := openLongContextRuntime(t, resuming)
	parked, err := restored.query[*protocol.RunDetail](ctx, "runs.get", readRun)
	if err != nil || !reflect.DeepEqual(parked, waiting) {
		t.Fatalf("after restart: Run = %+v, want original waiting Run %+v, error = %v", parked, waiting, err)
	}
	remaining, err := restored.query[*protocol.Page[protocol.Request]](ctx, "requests.list", readInterrupts)
	if err != nil || !reflect.DeepEqual(remaining, pending) {
		t.Fatalf("after restart: pending = %+v, want original question %+v, error = %v", remaining, pending, err)
	}
	after, err := restored.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", readCalls)
	if err != nil || !reflect.DeepEqual(after, before) || callsAfterRestart.Load() != 0 {
		t.Fatalf("after restart: original model records changed or requests were replayed, calls = %d, error = %v", callsAfterRestart.Load(), err)
	}
	resumed, events, err := restored.respondObserved(ctx, replyTo(question, answer))
	if err != nil || resumed.RootRunID != started.RunID || len(resumed.Resolutions) != 1 || resumed.Resolutions[0].RequestID != question.ID {
		t.Fatalf("resumed = %+v, error = %v", resumed, err)
	}
	awaitBoundary(t, events, "original Run after the answer")
	finished, err := restored.query[*protocol.RunDetail](ctx, "runs.get", readRun)
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed ||
		finished.Steps != wantCalls+1 || callsAfterRestart.Load() != 1 {
		t.Fatalf("after answer: Run = %+v, new model requests = %d, error = %v", finished, callsAfterRestart.Load(), err)
	}
	usage := finished.Usage
	in, inErr := strconv.ParseInt(waiting.Usage.Input, 10, 64)
	out, outErr := strconv.ParseInt(waiting.Usage.Output, 10, 64)
	if inErr != nil || outErr != nil || usage.Input != fmt.Sprint(in+resumedContext) ||
		usage.Output != fmt.Sprint(out+resumedTokens) || finished.ContextTokens != fmt.Sprint(resumedContext) {
		t.Fatalf("resumed call usage = %+v, context = %s, waiting usage = %+v", usage, finished.ContextTokens, waiting.Usage)
	}
}
