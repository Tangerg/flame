package bootstrap

import (
	"context"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	modernsqlite "modernc.org/sqlite"
)

const (
	parkCommit   = "AFTER UPDATE OF active_segment_id ON runs WHEN OLD.active_segment_id != '' AND NEW.active_segment_id = '' AND NEW.outcome = ''"
	resumeCommit = "AFTER UPDATE OF active_segment_id ON runs WHEN OLD.active_segment_id = '' AND NEW.active_segment_id != ''"
)

func cancelRequest(t *testing.T, api *protocolFixture, runID, reason string) protocol.CancelRunRequest {
	t.Helper()
	target := getRunRequest(t, api, runID)
	ctx := t.Context()
	detail, err := api.query[*protocol.RunDetail](ctx, "runs.get", target)
	if err != nil {
		t.Fatal(err)
	}
	action := detail.Run.Actions.Cancel
	if !action.Allowed() {
		t.Fatalf("cannot cancel %s: %+v", runID, detail.Run)
	}
	return protocol.CancelRunRequest{SessionKey: target.SessionKey, RunID: runID, Reason: reason, Condition: action.Condition}
}

func saveCancelRequest(t *testing.T, path string, request protocol.CancelRunRequest) protocol.CancelRunRequest {
	t.Helper()
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".request", data, 0o600); err != nil {
		t.Fatal(err)
	}
	return request
}

func loadCancelRequest(t *testing.T, path string) protocol.CancelRunRequest {
	t.Helper()
	data, err := os.ReadFile(path + ".request")
	if err != nil {
		t.Fatal(err)
	}
	var request protocol.CancelRunRequest
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func stopKey(key string) protocol.CommandOptions {
	return protocol.CommandOptions{IdempotencyKey: key}
}

// acceptedStop asks for the acceptance of a stop and not for the end of its Run.
func acceptedStop(key string) protocol.CommandOptions {
	return protocol.CommandOptions{IdempotencyKey: key, WaitMs: new(0)}
}

func stopRun(ctx context.Context, host *Instance, request protocol.CancelRunRequest, options protocol.CommandOptions) (*protocol.Cancellation, error) {
	return host.Endpoint().Call[protocol.CancelRunRequest, *protocol.Cancellation](ctx, delivery.RunsCancel, request, options)
}

type stopReply struct {
	value *protocol.Cancellation
	err   error
}

func stopAside(ctx context.Context, host *Instance, request protocol.CancelRunRequest, options protocol.CommandOptions) <-chan stopReply {
	replies := make(chan stopReply, 1)
	go func() {
		value, err := stopRun(ctx, host, request, options)
		replies <- stopReply{value, err}
	}()
	return replies
}

func awaitStop(t *testing.T, replies <-chan stopReply) (*protocol.Cancellation, error) {
	t.Helper()
	select {
	case reply := <-replies:
		return reply.value, reply.err
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("the stop was not answered")
		return nil, nil
	}
}

func requireStopRequested(t *testing.T, reply *protocol.Cancellation, err error, runID string) {
	t.Helper()
	if err != nil || *reply != (protocol.Cancellation{RunID: runID, State: protocol.CancellationRequested}) {
		t.Fatalf("stop of the open Run %s = %+v, %v", runID, reply, err)
	}
}

func requireStopEnded(t *testing.T, reply *protocol.Cancellation, err error, runID string, outcome runoutcome.Kind, detail string) {
	t.Helper()
	if err != nil || reply.RunID != runID || reply.State != protocol.CancellationAlreadyEnded || reply.Outcome == nil ||
		reply.Outcome.Kind != outcome || reply.Outcome.Detail != detail {
		t.Fatalf("stop of Run %s = %+v, %v; want it %s with %q", runID, reply, err, outcome, detail)
	}
}

func requireStopOfRemovedRun(t *testing.T, reply *protocol.Cancellation, err error) {
	t.Helper()
	failure, ok := errors.AsType[protocol.Failure](err)
	if !ok || !errors.Is(failure, protocol.ErrHistoryChanged) || !failure.Recorded() {
		t.Fatalf("recorded stop of a removed Run = %+v, %v; want history_changed", reply, err)
	}
}

// canceledRunRefusal is a database that refuses to store a canceled Run.
type canceledRunRefusal struct{ refused <-chan struct{} }

func registerCanceledRunRefusal(t *testing.T) canceledRunRefusal {
	t.Helper()
	refused := make(chan struct{})
	note := sync.OnceFunc(func() { close(refused) })
	if err := modernsqlite.RegisterScalarFunction("test_note_refused_cancellation", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			note()
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	return canceledRunRefusal{refused}
}

func (canceledRunRefusal) install(t *testing.T, home string) {
	t.Helper()
	questionCrashDatabase(t, home, `CREATE TRIGGER refuse_canceled_run BEFORE UPDATE OF ending ON runs WHEN NEW.outcome = 'canceled'
		BEGIN SELECT test_note_refused_cancellation(); SELECT RAISE(ABORT, 'canceled Run refused'); END`)
}

func (canceledRunRefusal) drop(t *testing.T, home string) {
	t.Helper()
	questionCrashDatabase(t, home, "DROP TRIGGER refuse_canceled_run")
}

// holdCommitReply withholds from its writer the reply to the first commit that
// fires the trigger. Readers already see that commit.
func holdCommitReply(t *testing.T, home, trigger string) (*persistence.Bundle, <-chan struct{}, func()) {
	t.Helper()
	committed, release := make(chan struct{}), make(chan struct{})
	stores := interceptCommit(t, home, trigger, func(context.Context, func() error) error {
		close(committed)
		<-release
		return nil
	})
	return stores, committed, sync.OnceFunc(func() { close(release) })
}

func interceptCommit(t *testing.T, home, trigger string, reply func(context.Context, func() error) error) *persistence.Bundle {
	t.Helper()
	var written atomic.Bool
	if err := modernsqlite.RegisterScalarFunction("test_note_held_write", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			written.Store(true)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	stores, err := persistence.Open(t.Context(), persistence.Config{
		DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	questionCrashDatabase(t, home, "CREATE TRIGGER note_held_write "+trigger+" BEGIN SELECT test_note_held_write(); END")
	var first sync.Once
	transact := stores.Transactor
	stores.Transactor = func(ctx context.Context, write func(context.Context) error) error {
		var observed bool
		err := transact(ctx, func(ctx context.Context) error {
			err := write(ctx)
			observed = written.Swap(false)
			return err
		})
		if observed && err == nil {
			first.Do(func() {
				err = reply(ctx, func() error { return transact(ctx, write) })
			})
		}
		return err
	}
	return stores
}

// runCancellationFixture runs the test in its own process, because the SQL
// functions a test registers belong to the whole process.
func runCancellationFixture(t *testing.T) bool {
	t.Helper()
	const fixture = "FLAME_TEST_CANCELLATION"
	if os.Getenv(fixture) == t.Name() {
		return true
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.v")
	child.Env = append(os.Environ(), fixture+"="+t.Name())
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("the cancellation fixture failed: %v\n%s", err, out)
	}
	return false
}
