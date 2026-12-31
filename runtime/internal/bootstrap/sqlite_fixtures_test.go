package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	modernsqlite "modernc.org/sqlite"
)

func execRuntimeSQL(t *testing.T, home, statement string) {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), statement)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
}

// Model a wall clock correction between a durable pause and restart.
// Only the parked Runs and their open Items are ahead of the new clock.
func simulateParkedClockCorrection(t *testing.T, home string) {
	t.Helper()
	execRuntimeSQL(t, home, fmt.Sprintf(`
    UPDATE runs SET updated_at = updated_at + %[1]d WHERE state = 'waiting';
    UPDATE history_items SET occurred_at = occurred_at + %[1]d WHERE json_extract(payload, '$.status') = 'running';`, int64(24*time.Hour)))
}

// The effect was dispatched after admission but before the process stopped.
func correctClockDuringInvocation(t *testing.T, home string) {
	t.Helper()
	execRuntimeSQL(t, home, fmt.Sprintf(`UPDATE tool_invocations SET started_at = started_at + %d WHERE finished_at IS NULL`, int64(24*time.Hour)))
}

type runEndRefusal struct{ refused <-chan struct{} }

func registerRunEndRefusal(t *testing.T) runEndRefusal {
	t.Helper()
	refused := make(chan struct{})
	note := sync.OnceFunc(func() { close(refused) })
	if err := modernsqlite.RegisterScalarFunction("test_note_refused_ending", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			note()
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	return runEndRefusal{refused}
}

func (runEndRefusal) install(t *testing.T, home, when string) {
	t.Helper()
	execRuntimeSQL(t, home, `CREATE TRIGGER refuse_run_ending BEFORE UPDATE OF ending ON runs WHEN `+when+`
		BEGIN SELECT test_note_refused_ending(); SELECT RAISE(ABORT, 'Run ending refused'); END`)
}

func (runEndRefusal) drop(t *testing.T, home string) {
	t.Helper()
	execRuntimeSQL(t, home, "DROP TRIGGER refuse_run_ending")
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
	execRuntimeSQL(t, home, "CREATE TRIGGER note_held_write "+trigger+" BEGIN SELECT test_note_held_write(); END")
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
