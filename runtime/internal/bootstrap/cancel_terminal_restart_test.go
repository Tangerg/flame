package bootstrap

import (
	"context"

	"reflect"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestCancelAndNaturalCompletionPreserveTerminalAcrossRestart(t *testing.T) {
	for _, naturalWins := range []bool{true, false} {
		name := "cancel wins"
		if naturalWins {
			name = "natural completion wins"
		}
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
			entered, finish := make(chan struct{}), make(chan struct{})
			model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
				if len(request.Tools) == 0 {
					return newReplyStub("terminal restart title").Call(ctx, request)
				}
				close(entered)
				select {
				case <-finish:
					return newReplyStub("naturally completed").Call(ctx, request)
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			})}
			host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model), home)
			ctx := t.Context()
			session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
			if err != nil {
				t.Fatal(err)
			}
			started, stream, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "finish this run"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			events := stream
			select {
			case <-entered:
			case <-time.After(lifecycleWaitBudget(t)):
				t.Fatal("model did not begin")
			}
			endpoint := host.Endpoint()
			options := runCommandOptions(endpoint, fixtureCommandKey("cancel-original"))

			type result struct {
				response *protocol.Cancellation
				err      error
			}
			stop := cancelRequest(t, api, started.RunID, "operator stopped")
			cancelReady, deliverCancel, canceled := make(chan struct{}), make(chan struct{}), make(chan result, 1)
			go func() {
				close(cancelReady)
				select {
				case <-deliverCancel:
				case <-t.Context().Done():
					return
				}
				response, err := endpoint.Call[protocol.CancelRunRequest, *protocol.Cancellation](ctx, delivery.RunsCancel, stop, options)
				canceled <- result{response, err}
			}()
			<-cancelReady
			if naturalWins {
				close(finish)
				awaitBoundary(t, events, "natural terminal")
			}
			close(deliverCancel)
			var cancellation result
			select {
			case cancellation = <-canceled:
			case <-time.After(lifecycleWaitBudget(t)):
				t.Fatal("cancel did not settle")
			}
			outcome := runoutcome.Canceled
			if naturalWins {
				outcome = runoutcome.Completed
				if cancellation.err != nil || cancellation.response == nil || cancellation.response.State != protocol.CancellationAlreadyEnded || cancellation.response.Outcome == nil || cancellation.response.Outcome.Kind != outcome {
					t.Fatalf("natural winner became cancellation: %+v,%v", cancellation.response, cancellation.err)
				}
			} else {
				if cancellation.err != nil || cancellation.response == nil || cancellation.response.Outcome.Kind != outcome {
					t.Fatalf("cancel winner=%+v,%v", cancellation.response, cancellation.err)
				}
				awaitBoundary(t, events, "canceled terminal")
			}
			before, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil || before.Run.Status != protocol.RunStatusFinished || before.Run.Outcome.Kind != outcome {
				t.Fatalf("terminal=%+v,%v", before, err)
			}
			if naturalWins && before.Run.Outcome.Detail != "" {
				t.Fatalf("cancel reason contaminated natural completion: %+v", before.Run.Outcome)
			}
			if !naturalWins && (before.Run.Outcome.Detail != "operator stopped" || len(before.Run.Outcome.Unresolved) != 0) {
				t.Fatalf("the abandoned model reply obscured the cancellation: %+v", before.Run.Outcome)
			}
			if err := host.Close(); err != nil {
				t.Fatal(err)
			}
			_, cold, _ := openProtocolRuntime(t, newReplyStub("must not run"))
			snapshot, err := cold.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil || !reflect.DeepEqual(snapshot, before) {
				t.Fatalf("cold terminal changed: %+v,%v; original=%+v", snapshot, err, before)
			}
		})
	}
}
