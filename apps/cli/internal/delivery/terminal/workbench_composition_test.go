package terminal

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
)

func observeTestWorkbench(open func() (*workbench.Store, error)) (func() (*workbench.Store, error), func() *workbench.Store) {
	var owner atomic.Pointer[workbench.Store]
	return func() (*workbench.Store, error) {
		store, err := open()
		if err == nil {
			owner.Store(store)
		}
		return store, err
	}, owner.Load
}

func openTestWorkbench(t testing.TB, directory string) (*workbench.Store, error) {
	t.Helper()
	store, err := persistentTestWorkbench(directory)()
	if err == nil {
		t.Cleanup(func() {
			if err := store.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	return store, err
}

func persistentTestWorkbench(directory string) func() (*workbench.Store, error) {
	return func() (*workbench.Store, error) {
		return localstate.Root(directory).OpenWorkbench(settings.Runtime{Endpoint: "http://127.0.0.1:1"}, "terminal-test")
	}
}

func inspectSessionWorkbench(t *testing.T, directory string) *sql.DB {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(directory, "targets", "*", "*", "terminal", "state.db"))
	if err != nil || len(found) != 1 {
		t.Fatalf("workbench databases = %q, %v", found, err)
	}
	address := url.URL{Scheme: "file", Path: filepath.ToSlash(found[0]), RawQuery: "mode=rw"}
	database, err := sql.Open("sqlite", address.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	return database
}
