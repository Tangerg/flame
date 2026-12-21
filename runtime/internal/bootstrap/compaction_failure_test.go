package bootstrap

import (
	"context"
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
