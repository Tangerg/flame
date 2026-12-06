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

func TestRuntimeFailurePreservesUnconfirmedModelCall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	entered, release := make(chan struct{}), make(chan struct{})
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return newReplyStub("unconfirmed model call").Call(ctx, request)
		}
		close(entered)
		select {
		case <-release:
			return newReplyStub("model returned before its settlement was refused").Call(ctx, request)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})}
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() { _ = host.Close() })

	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}})
	if err != nil {
		t.Fatal(err)
	}
	started, stream, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "complete this run"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	events := collectRunEvents(stream)
	waitForSignal(t, entered, "model dispatch")
	questionCrashDatabase(t, home, `CREATE TRIGGER refuse_model_settlement BEFORE INSERT ON execution_tree_commits
		BEGIN SELECT RAISE(ABORT, 'model settlement refused'); END`)
	close(release)
	waitForRunEvents(t, events, "writer failure terminal")

	request := protocol.GetRunRequest{RunID: started.RunID}
	before, err := api.GetRun(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if before.Status != protocol.RunStatusFinished || before.Outcome == nil || before.Outcome.Type != runoutcome.Lost ||
		before.Outcome.Loss == nil || before.Outcome.Loss.Reason != protocol.LossUnresolvedModelCall {
		t.Fatalf("writer stopped without retaining model uncertainty: %+v", before.Outcome)
	}
	effects := before.Outcome.UnresolvedEffects
	if len(effects) != 1 || effects[0].Cause != protocol.UnresolvedAtRuntimeFailure ||
		!strings.Contains(effects[0].Detail, "model settlement refused") {
		t.Fatalf("writer stopped without retaining the original failure: %+v", effects)
	}
	questionCrashDatabase(t, home, "DROP TRIGGER refuse_model_settlement")
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, cold := openProtocolRuntime(t, newReplyStub("must not run"))
	t.Cleanup(func() { _ = restarted.Close() })
	after, err := cold.GetRun(ctx, request)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("restart changed the writer failure: %+v, %v", after, err)
	}
}
