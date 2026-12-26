package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/sqljson"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

// State keeps the one value of a plugin as a document in a table of its own.
// Until a command changes it, the value is the initial one.
type State[V interface{ Snapshot() D }, D any] struct {
	table    string
	document sqljson.Column[D]
	initial  V
	restore  func(D) (V, error)
}

// NewState panics unless D has one portable JSON shape.
func NewState[V interface{ Snapshot() D }, D any](table string, initial V, restore func(D) (V, error)) State[V, D] {
	return State[V, D]{table: table, document: sqljson.New[D]("document"), initial: initial, restore: restore}
}

func (s State[V, D]) Schema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (id INTEGER PRIMARY KEY CHECK(id=1), %s)`, s.table, s.document.Definition())
}

func (s State[V, D]) Read(ctx context.Context, db framesqlite.Database) (value V, err error) {
	var document D
	err = db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT document FROM `+s.table).Scan(s.document.Into(&document))
	})
	if errors.Is(err, sql.ErrNoRows) {
		return s.initial, nil
	}
	if err != nil {
		return value, err
	}
	value, err = s.restore(document)
	if err != nil {
		// The same error refuses what a caller sends. Here it is a defect, so it
		// must not be recognized as a refusal.
		return value, fmt.Errorf("managed plugin: restore %s: %v", s.table, err)
	}
	return value, nil
}

// Update ends a command with the next value.
func (s State[V, D]) Update[R any](ctx context.Context, db framesqlite.Database, change func(V) (V, error), result func(V) R) (CommandPlan[R], error) {
	current, err := s.Read(ctx, db)
	if err != nil {
		return CommandPlan[R]{}, err
	}
	next, err := change(current)
	if err != nil {
		return CommandPlan[R]{}, err
	}
	return NewCommandPlan(result(next), func(ctx context.Context) error {
		_, err := db.Executor(ctx).ExecContext(ctx, `INSERT OR REPLACE INTO `+s.table+`(id,document) VALUES(1,?)`, s.document.Of(next.Snapshot()))
		return err
	})
}
