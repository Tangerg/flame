package bootstrap

import (
	"context"
	"io"
	"iter"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

func TestUnansweredRunPreservesCompletedModelCall(t *testing.T) {
	for _, test := range []struct {
		name    string
		message *chat.Message
		finish  chat.FinishReason
		code    string
		partial string
	}{
		{name: "usage only", finish: chat.FinishReasonStop, code: protocol.ProblemProviderRejected},
		{name: "private reasoning only", message: new(chat.NewAssistantMessage(chat.NewReasoningPart("", []byte("opaque")))), finish: chat.FinishReasonStop, code: protocol.ProblemIncompleteOutput},
		{name: "truncated answer", message: new(chat.NewAssistantMessage(chat.NewTextPart("unfinished"))), finish: chat.FinishReasonLength, code: protocol.ProblemIncompleteOutput, partial: "unfinished"},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			model := &terminalResponseModel{message: test.message, finish: test.finish}
			_, api, _ := openProtocolRuntime(t, model)
			ctx := t.Context()
			session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
				WorkspaceID: testWorkspaceID(t, api, home), Title: test.name,
			}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "answer"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, test.name)
			ended, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil {
				t.Fatal(err)
			}
			if ended.Run.Status != protocol.RunStatusFinished || ended.Run.Outcome == nil ||
				ended.Run.Outcome.Kind != runoutcome.Failed || ended.Run.Outcome.Problem == nil ||
				ended.Run.Outcome.Problem.Code != test.code {
				t.Fatalf("Run outcome = %+v, want failure %s", ended.Run.Outcome, test.code)
			}
			if ended.Steps != 1 || ended.Usage.Completeness == protocol.UsageUnknown ||
				ended.Usage.Input != "7" || ended.Usage.Output != "2" {
				t.Fatalf("Run lost completed model accounting: %+v", ended)
			}
			calls, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID})
			if err != nil || len(calls.Data) != 1 {
				t.Fatalf("model calls = %+v, %v", calls, err)
			}
			call := calls.Data[0]
			if call.State != protocol.ModelInvocationCompleted || call.Usage == nil ||
				call.Usage.Input != "7" || call.Usage.Output != "2" || (test.partial == "" && call.FirstOutputMS != nil) {
				t.Fatalf("completed model call = %+v", call)
			}
			items, err := api.query[*protocol.Page[protocol.Item]](ctx, "items.list", protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc})
			if err != nil {
				t.Fatal(err)
			}

			var answer string
			for _, item := range items.Data {
				if item.Kind != protocol.ItemAssistant {
					continue
				}
				if test.partial == "" || len(item.Body.Blocks) != 1 || answer != "" {
					t.Fatalf("unexpected assistant content: %+v", item)
				}
				answer = item.Body.Blocks[0].Text
			}
			if answer != test.partial || model.calls.Load() != 1 {
				t.Fatalf("visible answer = %q, calls = %d, want %q from one exchange", answer, model.calls.Load(), test.partial)
			}
		})
	}
}

type terminalResponseModel struct {
	calls   atomic.Int32
	message *chat.Message
	finish  chat.FinishReason
}

func (m *terminalResponseModel) Call(context.Context, *chat.Request) (*chat.Response, error) {
	m.calls.Add(1)
	return chat.NewResponse(m.message, m.finish, &chat.ResponseMetadata{
		Model: "test-model", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2},
	})
}

func (m *terminalResponseModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(m.Call(ctx, request))
}

func TestProviderFailureTerminalizesRunAndReleasesSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := &providerFailureThenReplyModel{}
	_, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "provider failure recovery",
	}})
	if err != nil {
		t.Fatal(err)
	}

	failed, failedEvents, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "fail once"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, failedEvents, "provider-failed Run")
	failedRun, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, failed.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if failedRun.Run.Status != protocol.RunStatusFinished || failedRun.Run.Outcome == nil ||
		failedRun.Run.Outcome.Kind != runoutcome.Failed || failedRun.Run.Outcome.Problem == nil ||
		failedRun.Run.Outcome.Problem.Code != protocol.ProblemRateLimited ||
		len(failedRun.Effects) != 0 || failedRun.Run.Outcome.Problem.RetryAfterMS != 1000 {
		t.Fatalf("provider-failed Run = %+v, want rate_limited with 1s minimum retry", failedRun)
	}

	followUp, followUpEvents, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "continue"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, followUpEvents, "post-failure Run")
	completed, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, followUp.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if completed.Run.Status != protocol.RunStatusFinished || completed.Run.Outcome == nil ||
		completed.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("post-failure Run = %+v, want completed", completed)
	}
	for runID, state := range map[string]protocol.ModelInvocationState{failed.RunID: protocol.ModelInvocationFailed, followUp.RunID: protocol.ModelInvocationCompleted} {
		calls, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: failed.SessionKey, RunID: runID})
		if err != nil || len(calls.Data) != 1 {
			t.Fatalf("model calls for %s = %+v, %v", runID, calls, err)
		}
		call := calls.Data[0]
		if call.State != state || call.RunID != runID || call.ID == "" || call.SessionKey != failed.SessionKey || call.Requested.Model == "" || call.StartedAt.IsZero() || call.EndedAt.Before(call.StartedAt) {
			t.Fatalf("model call = %+v, want %s", call, state)
		}
	}
}

// A lost reply changed nothing for the user: it costs the subtask its answer, not
// the task or the session.
func TestLostModelReplyOfASubtaskLeavesTheTaskToFinish(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	_, api, _ := openProtocolRuntime(t, delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		child, answered := delegatedChildOf(request)
		switch {
		case child != "":
			return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureUnknown, Cause: io.ErrUnexpectedEOF}
		case answered:
			return completedTextResponse("answered without the subtask"), nil
		default:
			return toolCallResponse(chat.ToolCall{ID: "delegate_a", Name: string(builtin.DelegateTask), Arguments: `{"summary":"A","instructions":"child work A"}`}), nil
		}
	})})
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "lost subtask reply",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate the work"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	current := awaitBoundary(t, events, "the task whose subtask lost its reply").Info.Current
	if current.Latest == nil || current.Latest.Outcome == nil || current.Latest.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("a lost subtask reply ended its task: %+v", current.Latest)
	}
	if len(current.Unresolved) != 0 || !current.Start.Allowed() {
		t.Fatalf("a lost subtask reply holds the session: %+v, start = %+v", current.Unresolved, current.Start)
	}
	runs, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
	if err != nil {
		t.Fatal(err)
	}
	child := slices.IndexFunc(runs.Data, func(run protocol.Run) bool { return run.ParentRunID == started.RunID })
	if child < 0 || runs.Data[child].Outcome == nil || runs.Data[child].Outcome.Kind != runoutcome.Failed {
		t.Fatalf("subtask without a reply = %+v", runs.Data)
	}
	calls, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: runs.Data[child].ID})
	if err != nil || len(calls.Data) != 1 {
		t.Fatalf("model calls of the subtask = %+v, %v", calls, err)
	}
	attempts, err := api.query[*protocol.Page[protocol.Attempt]](ctx, "invocations.attempts", protocol.ListAttemptsRequest{CallID: calls.Data[0].ID})
	if err != nil || len(attempts.Data) != 1 || attempts.Data[0].State != protocol.ModelInvocationUnknown {
		t.Fatalf("lost reply = %+v, %v, want one unknown attempt", attempts, err)
	}
}

type providerFailureThenReplyModel struct{ calls atomic.Int32 }

func (p *providerFailureThenReplyModel) Call(
	context.Context,
	*chat.Request,
) (*chat.Response, error) {
	if p.calls.Add(1) == 1 {
		return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureFailed, Cause: &run.FailureError{
			Kind:       run.FailureRateLimited,
			RetryAfter: 250 * time.Millisecond,
		}}
	}
	message := chat.NewAssistantMessage(chat.NewTextPart("recovered"))
	return chat.NewResponse(&message, chat.FinishReasonStop, nil)
}

func (p *providerFailureThenReplyModel) Stream(
	ctx context.Context,
	request *chat.Request,
) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(p.Call(ctx, request))
}
