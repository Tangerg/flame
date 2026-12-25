package sqlite

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/protocol"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const RuntimeTargetSchema = `CREATE TABLE IF NOT EXISTS runtime_target (id INTEGER PRIMARY KEY CHECK(id=1), store_id TEXT NOT NULL, generation TEXT NOT NULL)`

var ErrRuntimeTargetConflict = errors.New("managed plugin: private data belongs to another runtime store")

// BindRuntimeTarget lets private data that refers to Runtime identities belong to
// one Runtime store for good.
func BindRuntimeTarget(ctx context.Context, db framesqlite.Database, store protocol.Store) error {
	if store.ID == "" || store.Generation == "" {
		return errors.New("managed plugin: runtime store identity is required")
	}
	return db.RunInTx(ctx, func(ctx context.Context) error {
		connection := db.Executor(ctx)
		if _, err := connection.ExecContext(ctx, `INSERT INTO runtime_target(id,store_id,generation) VALUES(1,?,?) ON CONFLICT(id) DO NOTHING`, store.ID, store.Generation); err != nil {
			return err
		}
		var bound protocol.Store
		if err := connection.QueryRowContext(ctx, `SELECT store_id,generation FROM runtime_target WHERE id=1`).Scan(&bound.ID, &bound.Generation); err != nil {
			return err
		}
		if bound != store {
			return ErrRuntimeTargetConflict
		}
		return nil
	})
}
