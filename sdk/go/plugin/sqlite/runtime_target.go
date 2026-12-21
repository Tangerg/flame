package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/sdk/go/protocol"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const RuntimeTargetSchema = `CREATE TABLE IF NOT EXISTS runtime_target (id INTEGER PRIMARY KEY CHECK(id=1), store_id TEXT NOT NULL, generation TEXT NOT NULL)`

var ErrRuntimeTargetConflict = errors.New("managed plugin: private data belongs to another runtime store")

func CheckRuntimeTarget(ctx context.Context, db framesqlite.Database, store protocol.Store) error {
	if store.ID == "" || store.Generation == "" {
		return errors.New("managed plugin: runtime store identity is required")
	}
	var bound protocol.Store
	err := db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT store_id,generation FROM runtime_target WHERE id=1`).Scan(&bound.ID, &bound.Generation)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if bound != store {
		return ErrRuntimeTargetConflict
	}
	return nil
}

func BindRuntimeTarget(ctx context.Context, db framesqlite.Database, store protocol.Store) error {
	return db.RunInTx(ctx, func(ctx context.Context) error {
		if err := CheckRuntimeTarget(ctx, db, store); err != nil {
			return err
		}
		_, err := db.Executor(ctx).ExecContext(ctx, `INSERT INTO runtime_target(id,store_id,generation) VALUES(1,?,?) ON CONFLICT(id) DO NOTHING`, store.ID, store.Generation)
		return err
	})
}
