package runtimefixture

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

// RefuseWorkbenchWrites rejects the given SQLite trigger events until the
// returned function releases them together.
func RefuseWorkbenchWrites(t testing.TB, ctx context.Context, directory string, events ...string) func() {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(directory, "targets", "*", "*", "terminal", "state.db"))
	if err != nil || len(found) != 1 {
		t.Fatalf("workbench databases = %q, %v", found, err)
	}
	db, err := disttest.OpenExistingSQLite(found[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	apply := func(statements string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, "BEGIN IMMEDIATE;"+statements+"COMMIT;"); err != nil {
			t.Fatal(err)
		}
	}
	var install, remove string
	for i, event := range events {
		name := fmt.Sprintf("refuse_write_%d", i)
		install += "CREATE TRIGGER " + name + " BEFORE " + event + " BEGIN SELECT RAISE(ABORT, 'workbench write refused'); END;"
		remove += "DROP TRIGGER " + name + ";"
	}
	apply(install)
	return func() {
		t.Helper()
		apply(remove)
	}
}
