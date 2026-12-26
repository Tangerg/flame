package localstate

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

type workbenchStorage struct {
	folder
	lease    *filesystem.Lease
	database framesqlite.Database
}

// OpenWorkbench fails while another terminal has it.
func (r Root) OpenWorkbench(target settings.Runtime, scope string) (*workbench.Store, error) {
	place, err := r.open(target, scope, "terminal", "local drafts")
	if err != nil {
		return nil, err
	}
	lease, err := place.location.TryLease()
	if errors.Is(err, filesystem.ErrLeased) {
		return nil, errors.New("another flame terminal is working with this Runtime, finish it first")
	}
	if err != nil {
		return nil, err
	}
	var statements []string
	for _, table := range workbench.Tables() {
		statements = append(statements, fmt.Sprintf(
			`CREATE TABLE %s (key TEXT PRIMARY KEY, document TEXT NOT NULL CONSTRAINT "%s" CHECK(json_valid(document))) STRICT`, table.Name, table.Shape))
	}
	database, err := place.openDatabase(statements...)
	if err != nil {
		return nil, errors.Join(err, lease.Release())
	}
	store, err := workbench.Open(&workbenchStorage{folder: place, lease: lease, database: database})
	if err != nil {
		return nil, place.unreadable(err)
	}
	return store, nil
}

func (s *workbenchStorage) Close() error { return errors.Join(s.database.Close(), s.lease.Release()) }

func (s *workbenchStorage) Load(table string, visit func(key, document string) error) error {
	return s.read(s.database, `SELECT key, document FROM `+table+` ORDER BY key`, func(scan func(...any) error) error {
		var key, document string
		if err := scan(&key, &document); err != nil {
			return err
		}
		return visit(key, document)
	})
}

func (s *workbenchStorage) Commit(rows ...workbench.Row) error {
	return s.write(s.database, func(exec func(string, ...any) error) error {
		for _, row := range rows {
			var err error
			if row.Document == "" {
				err = exec(`DELETE FROM `+row.Table+` WHERE key = ?`, row.Key)
			} else {
				err = exec(`INSERT INTO `+row.Table+` (key, document) VALUES (?, ?)
					ON CONFLICT (key) DO UPDATE SET document = excluded.document`, row.Key, row.Document)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}
