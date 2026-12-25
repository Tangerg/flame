package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"sync"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

func TestStopDuringTheNaturalEndReportsHowTheRunEnded(t *testing.T) {
	if !runCancellationFixture(t) {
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
			payload, ok := args[0].([]byte)
			if !ok {
				return nil, errors.New("the Run transaction had no Scope head")
			}
			history, err := waitingChildScopeLog(payload)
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
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		close(entered)
		select {
		case <-finish:
			return reply.Call(ctx, request)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})}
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
	questionCrashDatabase(t, home, `CREATE TRIGGER gate_natural_exit_before_cancel BEFORE UPDATE OF outcome ON runs
		WHEN NEW.outcome = 'completed'
		BEGIN SELECT test_gate_natural_exit_before_cancel(
			(`+testSessionScopeBatches+`)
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
	questionCrashDatabase(t, home, "DROP TRIGGER gate_natural_exit_before_cancel")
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
