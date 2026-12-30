package disttest

import (
	"database/sql"
	"net/url"
	"path/filepath"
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
