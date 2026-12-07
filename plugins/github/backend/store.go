package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"time"

	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/sdk/go/sqlite"
)

const maxCacheBytes = 64 << 20

type response struct {
	body        []byte
	etag, links string
}
type store struct {
	db   sqlite.Database
	data string
}

func openStore(ctx context.Context, path string) (*store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{pluginstorage.CommandsSchema, reviewWorkSchema, projectReviewLinksSchema, issueDeliveriesSchema, teamSchema, intakeSchema, `CREATE TABLE IF NOT EXISTS responses (key TEXT PRIMARY KEY, etag TEXT NOT NULL, links TEXT NOT NULL, body BLOB NOT NULL, checked_at INTEGER NOT NULL)`})
	if err != nil {
		return nil, err
	}
	return &store{db: db, data: filepath.Dir(path)}, nil
}

func (c *store) readCache(ctx context.Context, key string) (response, error) {
	var result response
	err := c.db.Read(ctx, func(reader sqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT etag,links,body FROM responses WHERE key=?`, key).Scan(&result.etag, &result.links, &result.body)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return response{}, nil
	}
	if err != nil {
		return response{}, err
	}
	if result.etag == "" || len(result.body) == 0 {
		return response{}, errors.New("github: invalid retained conditional response")
	}
	return result, nil
}

func (c *store) saveCache(ctx context.Context, key string, result response) error {
	return c.db.RunInTx(ctx, func(ctx context.Context) error {
		connection := c.db.Executor(ctx)
		if result.etag == "" {
			_, err := connection.ExecContext(ctx, `DELETE FROM responses WHERE key=?`, key)
			return err
		}
		if _, err := connection.ExecContext(ctx, `INSERT INTO responses(key,etag,links,body,checked_at) VALUES(?,?,?,?,?) ON CONFLICT(key) DO UPDATE SET etag=excluded.etag,links=excluded.links,body=excluded.body,checked_at=excluded.checked_at`, key, result.etag, result.links, result.body, time.Now().UnixNano()); err != nil {
			return err
		}
		_, err := connection.ExecContext(ctx, `DELETE FROM responses WHERE key IN (SELECT key FROM (SELECT key,SUM(length(body)+octet_length(etag)+octet_length(links)+octet_length(key)) OVER (ORDER BY checked_at DESC,key) AS retained_bytes FROM responses) WHERE retained_bytes>?)`, maxCacheBytes)
		return err
	})
}
