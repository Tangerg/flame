package bootstrap

import (
	"context"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

const activeRootScopeExitEnv = "FLAME_TEST_ACTIVE_ROOT_SCOPE_EXIT"

func TestScopeRootCancellationTransactionCrashHelper(t *testing.T) {
	path := os.Getenv(activeRootScopeExitEnv)
	if path == "" {
		return
	}
	if err := modernsqlite.RegisterScalarFunction("test_exit_during_cancel_run_projection", 1,
		func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			payload, ok := args[0].([]byte)
			if !ok {
				return nil, errors.New("the Run transaction had no original Scope head")
			}
			log, err := waitingChildScopeLog(payload)
			if err != nil || !hasConfirmedScopeRootCancellation(log) {
				return nil, errors.Join(err, errors.New("the Run transaction did not see the original Scope Exit"))
			}
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("FLAME_HOME")
	model := newLifecycleModel()
	host, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	request := startCancelableActiveRoot(t, ctx, api, model, home)
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	questionCrashDatabase(t, home, fmt.Sprintf(`CREATE TRIGGER crash_scope_cancel_projection BEFORE UPDATE OF outcome ON runs
		WHEN NEW.run_id = '%s' AND NEW.outcome = 'canceled'
		BEGIN SELECT test_exit_during_cancel_run_projection(
			(`+testSessionScopeBatches+`)
		); END`, request.RunID))
	reply, err := stopRun(ctx, host, request, stopKey(activeRootCancelKey))
	t.Fatalf("the cancellation never reached the transaction cut: %+v, %v", reply, err)
}

func TestInterruptedRootCancellationReportsTheLostRun(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	path := filepath.Join(t.TempDir(), "original-cancel-request.json")
	requireCrash(t, "TestScopeRootCancellationTransactionCrashHelper", activeRootScopeExitEnv+"="+path)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var request protocol.CancelRunRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	history := readWaitingChildScopeLog(t, home)
	if controls := waitingChildHostControls(history, history.Root.String()); controls != 1 || hasConfirmedScopeRootCancellation(history) {
		t.Fatalf("the Scope Exit escaped the rolled-back Run transaction, with %d accepted controls", controls)
	}

	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var state protocol.RunStatus
	var outcome string
	if err := db.QueryRowContext(t.Context(), "SELECT state, outcome FROM runs WHERE run_id = ?", request.RunID).Scan(&state, &outcome); err != nil {
		t.Fatal(err)
	}
	if state != protocol.RunStatusRunning || outcome != "" {
		t.Fatalf("Run escaped its rolled-back Scope transaction: state=%s, outcome=%q", state, outcome)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	questionCrashDatabase(t, home, "DROP TRIGGER crash_scope_cancel_projection")

	var calls atomic.Int32
	reply := newReplyStub("only a new Run can dispatch after recovery")
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		calls.Add(1)
		return reply.Call(ctx, request)
	})}
	host, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	value, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, request.RunID))
	if err != nil || value.Run.Outcome == nil || value.Run.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("the Run had no confirmed terminal result after its writer died: %+v, %v", value, err)
	}
	stopped, err := stopRun(ctx, host, request, stopKey(activeRootCancelKey))
	requireStopEnded(t, stopped, err, request.RunID, runoutcome.Lost, value.Run.Outcome.Detail)
	if got := calls.Load(); got != 0 {
		t.Fatalf("recovery dispatched %d model calls", got)
	}
}

func hasConfirmedScopeRootCancellation(history scoperun.Log) bool {
	for _, entry := range history.Entries {
		if exit, ok := entry.Record.(scoperun.Exited); ok && exit.Process == history.Root &&
			exit.Termination.Cause() == scoperun.TerminationCauseHostCancellation {
			return true
		}
	}
	return false
}
