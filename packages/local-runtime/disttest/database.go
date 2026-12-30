package disttest

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// OpenExistingSQLite joins a test database without creating it. The owning
// process may still be committing a write when the test injects a fault.
// The caller's module registers the sqlite driver.
func OpenExistingSQLite(path string) (*sql.DB, error) {
	address := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	query := address.Query()
	query.Set("mode", "rw")
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "busy_timeout(5000)")
	address.RawQuery = query.Encode()
	return sql.Open("sqlite", address.String())
}

// RunSQLiteFixture runs the test in its own process because SQLite function
// registrations last for the life of the process. Only the child returns true.
func RunSQLiteFixture(t *testing.T, timeout time.Duration) bool {
	t.Helper()
	const fixture = "FLAME_TEST_SQLITE_FIXTURE"
	if os.Getenv(fixture) == t.Name() {
		return true
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.v")
	child.Env = append(os.Environ(), fixture+"="+t.Name())
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("the SQLite fixture failed: %v\n%s", err, out)
	}
	return false
}
