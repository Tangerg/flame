package bootstrap

import (
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	modernsqlite "modernc.org/sqlite"
)

const (
	cancelAcceptanceWrite = "acceptance write"
	cancelTerminalWrite   = "terminal write"
	parkedCancelKey       = "parked-root-original-cancellation"
	parkedCancelReason    = "Cancel the original parked Run"
	cancelCrashCutEnv     = "FLAME_TEST_CANCEL_CUT"
	cancelCrashPathEnv    = "FLAME_TEST_CANCEL_PATH"
)

var cancelWrites = map[string]string{
	cancelAcceptanceWrite: "BEFORE INSERT ON idempotency_records WHEN NEW.operation = 'cancel'",
	cancelTerminalWrite:   "BEFORE UPDATE OF ending ON runs WHEN NEW.outcome = 'canceled'",
}

func TestParkedCancellationCrashHelper(t *testing.T) {
	cut := os.Getenv(cancelCrashCutEnv)
	if cut == "" {
		return
	}
	if err := modernsqlite.RegisterScalarFunction("test_crash_cancellation", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("FLAME_HOME")
	model := newLifecycleModel()
	host, api, stores := openProtocolRuntime(t, model)
	fixture := &protocolLifecycleFixture{t: t, home: home, ctx: t.Context(), model: model, host: host, api: api, stores: stores}
	fixture.startAndPark(fixture.ctx)
	request := saveCancelRequest(t, os.Getenv(cancelCrashPathEnv), cancelRequest(t, api, fixture.started.RunID, parkedCancelReason))
	execRuntimeSQL(t, home, "CREATE TRIGGER crash_cancellation "+cancelWrites[cut]+" BEGIN SELECT test_crash_cancellation(); END")
	reply, err := stopRun(fixture.ctx, host, request, stopKey(parkedCancelKey))
	t.Fatalf("the cancellation did not reach its %s: %+v, %v", cut, reply, err)
}

func TestParkedCancellationSurvivesAProcessCrash(t *testing.T) {
	for _, cut := range []string{cancelAcceptanceWrite, cancelTerminalWrite} {
		t.Run(cut, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			path := filepath.Join(t.TempDir(), "parked-cancellation.json")
			requireCrash(t, "TestParkedCancellationCrashHelper", cancelCrashCutEnv+"="+cut, cancelCrashPathEnv+"="+path)
			execRuntimeSQL(t, home, "DROP TRIGGER crash_cancellation")
			simulateParkedClockCorrection(t, home)

			model := newLifecycleModel()
			model.calls.Store(1)
			host, api, _ := openProtocolRuntime(t, model)
			ctx := t.Context()
			request := loadCancelRequest(t, path)
			openQuestions := func() int {
				t.Helper()
				questions, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: request.RunID})
				if err != nil {
					t.Fatal(err)
				}
				return len(questions.Data)
			}
			if cut == cancelAcceptanceWrite {
				current, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, request.RunID))
				if err != nil || current.Run.Status != protocol.RunStatusWaiting || current.Run.Stopping || openQuestions() != 1 {
					t.Fatalf("the unaccepted stop changed its Run: %+v, %v", current, err)
				}
				reply, err := stopRun(ctx, host, request, stopKey(parkedCancelKey))
				requireStopEnded(t, reply, err, request.RunID, runoutcome.Canceled, parkedCancelReason)
			}
			// Nobody asks again for a stop that was accepted before the crash.
			ended := waitForProtocolRunTerminal(t, ctx, api, request.RunID)
			if ended.Run.Outcome == nil || ended.Run.Outcome.Kind != runoutcome.Canceled || ended.Run.Outcome.Detail != parkedCancelReason || openQuestions() != 0 {
				t.Fatalf("the accepted stop did not end its Run: %+v", ended)
			}
			reply, err := stopRun(ctx, host, request, stopKey(parkedCancelKey))
			requireStopEnded(t, reply, err, request.RunID, runoutcome.Canceled, parkedCancelReason)
			changed := request
			changed.Reason = "different cancellation"
			if reply, err := stopRun(ctx, host, changed, stopKey(parkedCancelKey)); !errors.Is(err, protocol.ErrKeyConflict) {
				t.Fatalf("a changed stop reused the original key: %+v, %v", reply, err)
			}
			if _, err := api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, api, request.SessionID)); err != nil {
				t.Fatal(err)
			}
			reply, err = stopRun(ctx, host, request, stopKey(parkedCancelKey))
			requireStopOfRemovedRun(t, reply, err)
		})
	}
}

func TestParkedCancellationSurvivesARefusedWrite(t *testing.T) {
	for _, cut := range []string{cancelAcceptanceWrite, cancelTerminalWrite} {
		t.Run(cut, func(t *testing.T) {
			fixture := newProtocolLifecycleFixture(t)
			fixture.startAndPark(fixture.ctx)
			request := cancelRequest(t, fixture.api, fixture.started.RunID, parkedCancelReason)
			execRuntimeSQL(t, fixture.home, "CREATE TRIGGER refuse_cancellation "+cancelWrites[cut]+" BEGIN SELECT RAISE(ABORT, 'cancellation write refused'); END")
			reply, err := stopRun(fixture.ctx, fixture.host, request, stopKey(parkedCancelKey))
			failure, ok := errors.AsType[protocol.Failure](err)
			if !ok || !errors.Is(failure, protocol.ErrInternal) || failure.Recorded() != (cut == cancelTerminalWrite) {
				t.Fatalf("the refused %s was reported as %+v, %v", cut, reply, err)
			}
			current, err := fixture.api.query[*protocol.RunDetail](fixture.ctx, "runs.get", getRunRequest(t, fixture.api, request.RunID))
			if err != nil || current.Run.Status != protocol.RunStatusWaiting || current.Run.Stopping {
				t.Fatalf("the refused %s changed the Run: %+v, %v", cut, current, err)
			}
			execRuntimeSQL(t, fixture.home, "DROP TRIGGER refuse_cancellation")
			reply, err = stopRun(fixture.ctx, fixture.host, request, stopKey(parkedCancelKey))
			requireStopEnded(t, reply, err, request.RunID, runoutcome.Canceled, parkedCancelReason)
		})
	}
}
