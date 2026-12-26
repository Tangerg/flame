package localstate

import (
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

var entryColumn = sqljson.New[journal.Entry]("entry")

type journalStorage struct {
	folder
	database framesqlite.Database
}

// OpenJournal shares the commands with the other flame processes of the user.
func (r Root) OpenJournal(target settings.Runtime, policy mutation.ReplayPolicy) (*journal.Journal, error) {
	place, err := r.open(target, policy.Scope(), "commands", "unconfirmed commands")
	if err != nil {
		return nil, err
	}
	database, err := place.openDatabase(`CREATE TABLE commands (id TEXT PRIMARY KEY, ` + entryColumn.Definition() + `) STRICT`)
	if err != nil {
		return nil, err
	}
	return journal.New(&journalStorage{folder: place, database: database}, policy), nil
}

func (s *journalStorage) Close() error { return s.database.Close() }

func (s *journalStorage) Entries() ([]journal.Entry, error) {
	var entries []journal.Entry
	err := s.read(s.database, `SELECT entry FROM commands`, func(scan func(...any) error) error {
		var entry journal.Entry
		if err := scan(entryColumn.Into(&entry)); err != nil {
			return s.unreadable(err)
		}
		entries = append(entries, entry)
		return nil
	})
	return entries, err
}

func (s *journalStorage) Add(entry journal.Entry) error {
	return s.write(s.database, func(exec func(string, ...any) error) error {
		return exec(`INSERT INTO commands (id, entry) VALUES (?, ?)`, entry.ID, entryColumn.Of(entry))
	})
}

func (s *journalStorage) Remove(id mutation.CommandID) error {
	return s.write(s.database, func(exec func(string, ...any) error) error {
		return exec(`DELETE FROM commands WHERE id = ?`, id)
	})
}
