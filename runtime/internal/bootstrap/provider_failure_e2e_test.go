package bootstrap

import (
	"context"
	"iter"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestUsageOnlyResponsePersistsCompletedCallAndRejectedRun(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := &usageOnlyProviderModel{}
	_, api, _ := openProtocolRuntime(t, model)
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "usage without content",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "answer"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "usage-only response")
	ended, err := api.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if ended.Run.Status != protocol.RunStatusFinished || ended.Run.Outcome == nil ||
		ended.Run.Outcome.Kind != runoutcome.Failed || ended.Run.Outcome.Problem == nil ||
		ended.Run.Outcome.Problem.Code != protocol.ProblemProviderRejected {
		t.Fatalf("Run = %+v, want Scope's definite response rejection", ended)
	}
	if ended.Steps != 1 || ended.Usage.Completeness == protocol.UsageUnknown ||
		ended.Usage.Input != "7" || ended.Usage.Output != "2" {
		t.Fatalf("Run lost completed model accounting: %+v", ended)
	}
	calls, err := api.ListModelInvocations(ctx, protocol.ListModelInvocationsRequest{RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 {
		t.Fatalf("model calls = %+v, %v", calls, err)
	}
	call := calls.Data[0]
	if call.State != protocol.ModelInvocationCompleted || call.Usage == nil ||
		call.Usage.InputTokens != 7 || call.Usage.OutputTokens != 2 || call.FirstOutputLatencyMillis != nil {
		t.Fatalf("completed model call = %+v", call)
	}
	items, err := api.ListItems(ctx, protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items.Data {
		if item.Kind == protocol.ItemAssistant {
			t.Fatalf("usage-only response invented content: %+v", item)
		}
	}
	if model.calls.Load() != 1 {
		t.Fatalf("model calls = %d, want no retry after Scope rejection", model.calls.Load())
	}
}

type usageOnlyProviderModel struct{ calls atomic.Int32 }

func (m *usageOnlyProviderModel) Call(context.Context, *chat.Request) (*chat.Response, error) {
	m.calls.Add(1)
	return chat.NewResponse(&chat.Output{FinishReason: chat.FinishReasonStop}, &chat.ResponseMetadata{
		Model: "test-model", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2},
	})
}

func (m *usageOnlyProviderModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(m.Call(ctx, request))
}

func TestProviderFailureTerminalizesRunAndReleasesSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := &providerFailureThenReplyModel{}
	_, api, _ := openProtocolRuntime(t, model)
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "provider failure recovery",
	})
	if err != nil {
		t.Fatal(err)
	}

	failed, failedEvents, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "fail once"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, failedEvents, "provider-failed Run")
	failedRun, err := api.GetRun(ctx, getRunRequest(t, api, failed.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if failedRun.Run.Status != protocol.RunStatusFinished || failedRun.Run.Outcome == nil ||
		failedRun.Run.Outcome.Kind != runoutcome.Failed || failedRun.Run.Outcome.Problem == nil ||
		failedRun.Run.Outcome.Problem.Code != protocol.ProblemRateLimited ||
		failedRun.Run.Outcome.Problem.RetryAfterMS != 1000 {
		t.Fatalf("provider-failed Run = %+v, want rate_limited with 1s minimum retry", failedRun)
	}

	followUp, followUpEvents, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "continue"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, followUpEvents, "post-failure Run")
	completed, err := api.GetRun(ctx, getRunRequest(t, api, followUp.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if completed.Run.Status != protocol.RunStatusFinished || completed.Run.Outcome == nil ||
		completed.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("post-failure Run = %+v, want completed", completed)
	}
	for runID, state := range map[string]protocol.ModelInvocationState{failed.RunID: protocol.ModelInvocationFailed, followUp.RunID: protocol.ModelInvocationCompleted} {
		calls, err := api.ListModelInvocations(ctx, protocol.ListModelInvocationsRequest{RunID: runID})
		if err != nil || len(calls.Data) != 1 {
			t.Fatalf("model calls for %s = %+v, %v", runID, calls, err)
		}
		call := calls.Data[0]
		if call.State != state || call.RunID != runID || call.CallID == "" || call.SegmentID == "" || call.StartedAt.IsZero() || call.SettledAt.Before(call.StartedAt) {
			t.Fatalf("model call = %+v, want %s", call, state)
		}
	}
}

type providerFailureThenReplyModel struct {
	calls atomic.Int32
}

func (p *providerFailureThenReplyModel) Call(
	context.Context,
	*chat.Request,
) (*chat.Response, error) {
	if p.calls.Add(1) == 1 {
		return nil, &run.FailureError{
			Kind:       run.FailureRateLimited,
			RetryAfter: 250 * time.Millisecond,
		}
	}
	message := chat.NewAssistantMessage(chat.NewTextPart("recovered"))
	return chat.NewResponse(&chat.Output{
		Message: &message, FinishReason: chat.FinishReasonStop,
	}, nil)
}

func (p *providerFailureThenReplyModel) Stream(
	ctx context.Context,
	request *chat.Request,
) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(p.Call(ctx, request))
}
