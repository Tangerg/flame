package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"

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

// runSQLiteFixture runs the test in its own process, because the SQL
// functions a test registers belong to the whole process.
func runSQLiteFixture(t *testing.T) bool {
	t.Helper()
	const fixture = "FLAME_TEST_SQLITE_FIXTURE"
	if os.Getenv(fixture) == t.Name() {
		return true
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.v")
	child.Env = append(os.Environ(), fixture+"="+t.Name())
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("the SQLite fixture failed: %v\n%s", err, out)
	}
	return false
}
