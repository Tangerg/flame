package bootstrap

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestRefusedHistoryWriteEndsTheRunWithItsCause(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	entered, release := make(chan struct{}), make(chan struct{})
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return newReplyStub("refused history write").Call(ctx, request)
		}
		close(entered)
		select {
		case <-release:
			return newReplyStub("model returned before the history refused its reply").Call(ctx, request)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})}
	host, api, _ := openProtocolRuntime(t, model)

	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	started, stream, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "complete this run"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	events := stream
	waitForSignal(t, entered, "model dispatch")
	questionCrashDatabase(t, home, `CREATE TRIGGER refuse_model_settlement BEFORE INSERT ON execution_tree_commits
		BEGIN SELECT RAISE(ABORT, 'model settlement refused'); END`)
	close(release)
	awaitBoundary(t, events, "writer failure terminal")

	request := protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID}
	before, err := api.query[*protocol.RunDetail](ctx, "runs.get", request)
	if err != nil {
		t.Fatal(err)
	}
	if before.Run.Status != protocol.RunStatusFinished || before.Run.Outcome == nil || before.Run.Outcome.Kind != runoutcome.Failed ||
		before.Run.Outcome.Problem == nil || !strings.Contains(before.Run.Outcome.Problem.Message, "model settlement refused") {
		t.Fatalf("the Run ended without the refused write: %+v", before.Run.Outcome)
	}
	questionCrashDatabase(t, home, "DROP TRIGGER refuse_model_settlement")
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	_, cold, _ := openProtocolRuntime(t, newReplyStub("must not run"))
	after, err := cold.query[*protocol.RunDetail](ctx, "runs.get", request)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("restart changed the writer failure: %+v, %v", after, err)
	}
	calls, err := cold.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 {
		t.Fatalf("model calls = %+v, %v", calls, err)
	}
	attempts, err := cold.query[*protocol.Page[protocol.Attempt]](ctx, "invocations.attempts", protocol.ListAttemptsRequest{CallID: calls.Data[0].ID})
	if err != nil || len(attempts.Data) != 1 || attempts.Data[0].State != protocol.ModelInvocationCompleted {
		t.Fatalf("answered model call = %+v, %v, want one completed attempt", attempts, err)
	}
	if current, err := cold.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID}); err != nil || len(current.Current.Unresolved) != 0 || !current.Current.Start.Allowed() {
		t.Fatalf("a refused history write holds the session: %+v, %v", current, err)
	}
}
