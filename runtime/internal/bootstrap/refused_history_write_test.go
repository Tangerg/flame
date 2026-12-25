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

func TestAnswerThatCannotBeRecordedEndsItsRun(t *testing.T) {
	for _, test := range []struct {
		name    string
		refusal string
		call    protocol.ModelCallState
	}{
		{name: "in the history", call: protocol.ModelCallCompleted, refusal: `BEFORE INSERT ON execution_tree_commits`},
		{name: "on its model call", call: protocol.ModelCallUnknown, refusal: `BEFORE UPDATE OF state ON model_calls WHEN NEW.state = 'completed'`},
	} {
		t.Run(test.name, func(t *testing.T) {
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
					return newReplyStub("the model answered").Call(ctx, request)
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
			started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "complete this run"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			waitForSignal(t, entered, "model dispatch")
			questionCrashDatabase(t, home, `CREATE TRIGGER refuse_answer `+test.refusal+`
				BEGIN SELECT RAISE(ABORT, 'the answer was refused'); END`)
			close(release)
			awaitBoundary(t, events, "the Run whose answer was refused")

			request := protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID}
			before, err := api.query[*protocol.RunDetail](ctx, "runs.get", request)
			if err != nil {
				t.Fatal(err)
			}
			if before.Run.Status != protocol.RunStatusFinished || before.Run.Outcome == nil || before.Run.Outcome.Kind != runoutcome.Failed ||
				before.Run.Outcome.Problem == nil || !strings.Contains(before.Run.Outcome.Problem.Message, "the answer was refused") {
				t.Fatalf("the Run ended without the refused write: %+v", before.Run.Outcome)
			}
			questionCrashDatabase(t, home, "DROP TRIGGER refuse_answer")
			if err := host.Close(); err != nil {
				t.Fatal(err)
			}
			_, cold, _ := openProtocolRuntime(t, newReplyStub("must not run"))
			after, err := cold.query[*protocol.RunDetail](ctx, "runs.get", request)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("restart changed the refused Run: %+v, %v", after, err)
			}
			if calls := cold.modelCalls(t, started.SessionKey, started.RunID); len(calls) != 1 || calls[0].State != test.call {
				t.Fatalf("model calls = %+v, want one %s", calls, test.call)
			}
			if current, err := cold.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID}); err != nil || len(current.Current.Unresolved) != 0 || !current.Current.Start.Allowed() {
				t.Fatalf("the refused write holds the session: %+v, %v", current, err)
			}
		})
	}
}
