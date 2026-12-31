package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

func TestStopDuringTheNaturalEndReportsHowTheRunEnded(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	completing, commit := make(chan struct{}), make(chan struct{})
	releaseCommit := sync.OnceFunc(func() { close(commit) })
	holdCommit := sync.OnceFunc(func() {
		close(completing)
		<-commit
	})
	err := modernsqlite.RegisterScalarFunction("test_gate_natural_exit_before_cancel", 1,
		func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			history, err := decodeStoredScopeLog(args[0])
			if err != nil || !scopeRootCompleted(history) {
				return nil, errors.Join(err, errors.New("the Scope root did not complete in the Run transaction"))
			}
			holdCommit()
			return nil, nil
		})
	if err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	entered, finish := make(chan struct{}), make(chan struct{})
	reply := newReplyStub(rootCompletionReply)
	model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		close(entered)
		select {
		case <-finish:
			return reply.Call(ctx, request)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	host, api, _ := openProtocolRuntime(t, model)
	defer releaseCommit()
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancellation racing natural completion",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "complete the original Run"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, entered, "the original Run's model")
	execRuntimeSQL(t, home, `CREATE TRIGGER gate_natural_exit_before_cancel BEFORE UPDATE OF ending ON runs
		WHEN NEW.outcome = 'completed'
		BEGIN SELECT test_gate_natural_exit_before_cancel(
			(`+selectRunScopeLog+`)
		); END`)
	request := cancelRequest(t, api, started.RunID, activeRootCancelReason)
	close(finish)
	waitForSignal(t, completing, "the natural Scope Exit in its SQLite transaction")
	stop := stopAside(ctx, host, request, stopKey(activeRootCancelKey))
	releaseCommit()
	stopped, err := awaitStop(t, stop)
	requireStopEnded(t, stopped, err, started.RunID, runoutcome.Completed, "")
	awaitBoundary(t, events, "the original natural Run completion")
	history := readWaitingChildScopeLog(t, home)
	if controls := waitingChildHostControls(history, history.Root.String()); controls != 0 {
		t.Fatalf("the completed Run received %d cancellation controls", controls)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	execRuntimeSQL(t, home, "DROP TRIGGER gate_natural_exit_before_cancel")
	restarted, cold, _ := openProtocolRuntime(t, newReplyStub("the original Run is already completed"))
	stopped, err = stopRun(ctx, restarted, request, stopKey(activeRootCancelKey))
	requireStopEnded(t, stopped, err, started.RunID, runoutcome.Completed, "")
	if _, err := cold.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, cold, session.ID)); err != nil {
		t.Fatal(err)
	}
	stopped, err = stopRun(ctx, restarted, request, stopKey(activeRootCancelKey))
	requireStopOfRemovedRun(t, stopped, err)
	if stopped, err := stopRun(ctx, restarted, request, stopKey(activeRootCancelKey+"-after-delete")); !errors.Is(err, protocol.ErrNotFound) {
		t.Fatalf("a new key did not report the deleted Run: %+v, %v", stopped, err)
	}
}

func TestShutdownDuringARefusedCompletion(t *testing.T) {
	for _, test := range []struct {
		name         string
		resumeWrites bool
		want         runoutcome.Kind
	}{
		{"storage_recovers_during_shutdown", true, runoutcome.Completed},
		{"storage_recovers_after_shutdown", false, runoutcome.Lost},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
				return
			}
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			refusal := registerRunEndRefusal(t)

			// Another model call tells us when shutdown reaches active executions.
			const active = "Keep running until shutdown"
			entered, canceled := make(chan struct{}), make(chan struct{})
			reply := newReplyStub(rootCompletionReply)
			model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
				if requestContainsText(request, active) {
					close(entered)
					<-ctx.Done()
					close(canceled)
					return nil, ctx.Err()
				}
				return reply.Call(ctx, request)
			})
			host, api, _ := openProtocolRuntime(t, model)
			ctx := t.Context()
			start := func(title string) protocol.GetRunRequest {
				t.Helper()
				session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
					WorkspaceID: testWorkspaceID(t, api, home), Title: title,
				}})
				if err != nil {
					t.Fatal(err)
				}
				started, _, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: title}}, nil)
				if err != nil {
					t.Fatal(err)
				}
				return protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID}
			}
			start(active)
			waitForSignal(t, entered, "the active model")
			refusal.install(t, home, "NEW.outcome = 'completed'")
			finishing := start("Finish before shutdown")
			waitForSignal(t, refusal.refused, "the completed Run's first terminal write")
			stopped := make(chan error, 1)
			go func() { stopped <- host.Close() }()
			waitForSignal(t, canceled, "shutdown cancellation of the active model")
			if test.resumeWrites {
				refusal.drop(t, home)
			}
			if err := <-stopped; err != nil {
				t.Fatal(err)
			}
			if !test.resumeWrites {
				refusal.drop(t, home)
			}
			_, cold, _ := openProtocolRuntime(t, newReplyStub("no new request"))
			detail, err := cold.query[*protocol.RunDetail](ctx, "runs.get", finishing)
			if err != nil {
				t.Fatal(err)
			}
			if outcome := detail.Run.Outcome; outcome == nil || outcome.Kind != test.want {
				t.Fatalf("recovered outcome = %+v, want %s", outcome, test.want)
			}
		})
	}
}
