package bootstrap

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestRuntimeRejectsTruncatedSummaryBeforeReplacingHistory(t *testing.T) {
	longRun := &longContextModel{}
	var stores *persistence.Bundle
	var sessionID string
	var original []chat.Message
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if !isCompactionRequest(request) {
			return longRun.Call(ctx, request)
		}
		var err error
		original, err = stores.Conversations.Read(ctx, testsupport.MustSessionID(sessionID))
		if err != nil {
			return nil, err
		}
		response := completedTextResponse("## Goal\nKeep the original")
		response.FinishReason = chat.FinishReasonLength
		return response, nil
	})}
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	host, api, storage := openLongContextRuntime(t, model)
	stores = storage
	activateContinuityCompaction(t, host)
	ctx := t.Context()
	endpoint := host.Endpoint()
	options := protocol.CommandOptions{}
	created := endpoint.Invoke(ctx, delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "truncated compaction summary",
	}}, protocol.CommandOptions{IdempotencyKey: "compaction-test-create-session"})
	if created.Failure != nil {
		t.Fatal(created.Failure)
	}
	sessionID = created.Value.(*protocol.SessionInfo).ID
	startOptions := options
	startOptions.IdempotencyKey = "truncated-summary-start"
	openingChanges := observeBefore(t, ctx, api, sessionID)
	started := endpoint.Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(&openingChanges.view.Info),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "Continue the long tool loop."}},
	}, startOptions)
	if started.Failure != nil {
		t.Fatal(started.Failure)
	}
	openingChanges.rootID = started.Value.(*protocol.Started).RunID
	awaitBoundary(t, openingChanges, "original opening")
	finished := endpoint.Invoke(ctx, delivery.RunsGet, protocol.GetRunRequest{SessionKey: created.Value.(*protocol.SessionInfo).Key(),
		RunID: started.Value.(*protocol.Started).RunID,
	}, options)
	if finished.Failure != nil {
		t.Fatal(finished.Failure)
	}
	outcome := finished.Value.(*protocol.RunDetail).Run.Outcome
	completionFailure := (&chatclient.OutputCompletionError{FinishReason: chat.FinishReasonLength}).Error()
	if outcome == nil || outcome.Kind != runoutcome.Failed || outcome.Problem == nil ||
		!strings.Contains(outcome.Problem.Message, completionFailure) {
		t.Fatalf("Run outcome = %+v, want incomplete summary failure", outcome)
	}
	history, err := stores.Conversations.Read(ctx, testsupport.MustSessionID(sessionID))
	if err != nil {
		t.Fatal(err)
	}
	if len(original) == 0 || !reflect.DeepEqual(history, original) {
		t.Fatal("failed compaction did not preserve the original model history")
	}
	mainCalls, _, compactedCalls, _ := longRun.Snapshot()
	if mainCalls > modelCallsBeforeMidRunCompaction || compactedCalls != 0 {
		t.Fatalf("model calls = %d/%d compacted, want no continuation from a truncated summary", mainCalls, compactedCalls)
	}
}

func TestUnfinishedCompactionLeavesTheSessionReady(t *testing.T) {
	for _, test := range []struct {
		name    string
		cancel  bool
		outcome runoutcome.Kind
	}{
		{name: "lost summary", outcome: runoutcome.Failed},
		{name: "canceled", cancel: true, outcome: runoutcome.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			summarizing := make(chan struct{})
			longRun := &longContextModel{}
			model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
				if !isCompactionRequest(request) {
					return longRun.Call(ctx, request)
				}
				close(summarizing)
				if !test.cancel {
					return nil, io.ErrUnexpectedEOF
				}
				<-ctx.Done()
				return nil, ctx.Err()
			})}
			home := disttest.TempDirectory(t)
			t.Setenv("FLAME_HOME", home)
			host, api, _ := openLongContextRuntime(t, model)
			activateContinuityCompaction(t, host)
			ctx := t.Context()
			session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
				WorkspaceID: testWorkspaceID(t, api, home),
			}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Continue the long tool loop."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			waitForSignal(t, summarizing, "context summary")
			if test.cancel {
				if _, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, started.RunID, "stop")); err != nil {
					t.Fatal(err)
				}
			}
			current := awaitBoundary(t, events, test.name).Info.Current
			if current.Latest == nil || current.Latest.Outcome == nil || current.Latest.Outcome.Kind != test.outcome {
				t.Fatalf("Run ended with %+v, want %s", current.Latest, test.outcome)
			}
			if unresolved := current.Latest.Outcome.Unresolved; len(unresolved) != 0 || !current.Start.Allowed {
				t.Fatalf("a model call that was never made blocks the session: %+v, start = %+v", unresolved, current.Start)
			}
		})
	}
}
