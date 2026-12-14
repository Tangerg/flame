package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"iter"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/invocation"
)

const completedResponsesModel = "gpt-5.6-sol"

func serveCompletedResponses(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/responses/input_tokens"):
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"object":"response.input_tokens","input_tokens":16}`)
	case strings.HasSuffix(r.URL.Path, "/responses"):
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\n", `{"type":"response.output_text.delta","item_id":"message","output_index":0,"content_index":0,"delta":"completed"}`)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", fmt.Sprintf(`{"type":"response.completed","response":{"id":"response","model":%q,"status":"completed","output":[{"type":"message","id":"message","role":"assistant","content":[{"type":"output_text","text":"completed"}]}],"usage":{"input_tokens":7,"output_tokens":3}}}`, completedResponsesModel))
	default:
		http.NotFound(w, r)
	}
}

type replyStub struct {
	reply string
}

func newReplyStub(reply string) *replyStub {
	return &replyStub{reply: reply}
}

func (r *replyStub) Call(_ context.Context, _ *chat.Request) (*chat.Response, error) {
	message := chat.NewAssistantMessage(chat.NewTextPart(r.reply))
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, nil)
}

func (r *replyStub) Stream(ctx context.Context, req *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(r.Call(ctx, req))
}

type lifecycleModel struct {
	calls              atomic.Int32
	firstCallStarted   chan struct{}
	releaseFirstCall   chan struct{}
	resumedCallStarted chan struct{}
	releaseResumedCall chan struct{}
	firstStartedOnce   sync.Once
	resumedStartedOnce sync.Once
}

func newLifecycleModel() *lifecycleModel {
	return &lifecycleModel{
		firstCallStarted:   make(chan struct{}),
		releaseFirstCall:   make(chan struct{}),
		resumedCallStarted: make(chan struct{}),
		releaseResumedCall: make(chan struct{}),
	}
}

func (l *lifecycleModel) Call(ctx context.Context, _ *chat.Request) (*chat.Response, error) {
	switch l.calls.Add(1) {
	case 1:
		l.firstStartedOnce.Do(func() { close(l.firstCallStarted) })
		select {
		case <-l.releaseFirstCall:
		case <-ctx.Done():
			return nil, &invocation.Failure{Kind: invocation.FailureNotExecuted, Cause: ctx.Err()}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
			ID:        "call_question",
			Name:      "ask_user",
			Arguments: `{"questions":[{"question":"Continue the lifecycle check?"}]}`,
		}))
		return chat.NewResponse(&chat.Output{
			Message: &message, FinishReason: chat.FinishReasonToolCalls,
		}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	default:
		l.resumedStartedOnce.Do(func() { close(l.resumedCallStarted) })
		select {
		case <-l.releaseResumedCall:
			message := chat.NewAssistantMessage(chat.NewTextPart("settled before cancellation"))
			return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
		case <-ctx.Done():
			return nil, &invocation.Failure{Kind: invocation.FailureNotExecuted, Cause: ctx.Err()}
		}
	}
}

func (l *lifecycleModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(l.Call(ctx, request))
}

func loadToolsCall(id string, names ...string) chat.ToolCall {
	arguments, err := json.Marshal(builtin.SearchToolsArguments{Names: names})
	if err != nil {
		panic(err)
	}
	return chat.ToolCall{ID: id, Name: string(builtin.SearchTools), Arguments: string(arguments)}
}

// deferredToolCall makes call once the request offers its tool, and until then
// asks search_tools to select that deferred tool.
func deferredToolCall(request *chat.Request, discoveryID string, call chat.ToolCall) chat.ToolCall {
	for _, definition := range request.Tools {
		if definition.Name == call.Name {
			return call
		}
	}
	return loadToolsCall(discoveryID, call.Name)
}

// clonedToolResults copies every tool result the request carries, so later
// requests cannot alias what the test inspects.
func clonedToolResults(messages []chat.Message) []chat.ToolResult {
	var results []chat.ToolResult
	for _, message := range messages {
		for _, part := range message.Parts {
			if part.ToolResult == nil {
				continue
			}
			result := *part.ToolResult
			result.Output = result.Output.Clone()
			results = append(results, result)
		}
	}
	return results
}

func toolBatchResponse(finish chat.FinishReason, calls []chat.ToolCall) (*chat.Response, error) {
	parts := make([]chat.Part, 0, len(calls))
	for _, call := range calls {
		parts = append(parts, chat.NewToolCallPart(call))
	}
	message := chat.NewAssistantMessage(parts...)
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: finish}, nil)
}
