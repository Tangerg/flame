package main

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
)

type store struct {
	db     sqlite.Database
	reader capture.Reader
}

var errStoredSnapshot = errors.New("web: invalid stored snapshot")

func openStore(ctx context.Context, path string) (*store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{`CREATE TABLE IF NOT EXISTS snapshots (id TEXT PRIMARY KEY, content TEXT NOT NULL CHECK(json_valid(content)))`, pluginstorage.CommandsSchema})
	if err != nil {
		return nil, err
	}
	return &store{db: db}, nil
}

func (s *store) read(ctx context.Context, id string) (capture.Document, error) {
	var raw []byte
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT content FROM snapshots WHERE id=?`, id).Scan(&raw)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return capture.Document{}, capture.ErrNotFound
	}
	if err != nil {
		return capture.Document{}, err
	}
	document, err := s.reader.Open(id, raw)
	if err != nil {
		return capture.Document{}, errors.Join(errStoredSnapshot, err)
	}
	return document, nil
}

func (s *store) capture(ctx context.Context, content capture.Content) (capture.Document, error) {
	document, encoded, err := capture.Encode(content)
	if err != nil {
		return capture.Document{}, err
	}
	payload := string(encoded)
	err = s.db.RunInTx(ctx, func(ctx context.Context) error {
		conn := s.db.Executor(ctx)
		result, err := conn.ExecContext(ctx, `INSERT INTO snapshots(id,content) VALUES(?,?) ON CONFLICT(id) DO NOTHING`, document.ID(), payload)
		if err != nil {
			return err
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if inserted == 0 {
			var matches bool
			if err := conn.QueryRowContext(ctx, `SELECT content=? FROM snapshots WHERE id=?`, payload, document.ID()).Scan(&matches); err != nil {
				return err
			}
			if !matches {
				return errStoredSnapshot
			}
			return nil
		}
		_, err = conn.ExecContext(ctx, `DELETE FROM snapshots WHERE id IN (
			SELECT id FROM (
				SELECT id, row_number() OVER newest AS position, sum(octet_length(content)) OVER newest AS bytes
				FROM snapshots WINDOW newest AS (ORDER BY rowid DESC)
			) WHERE position>? OR bytes>?
		)`, capture.MaxDocuments, capture.MaxArchiveBytes)
		return err
	})
	if err != nil {
		return capture.Document{}, err
	}
	return document, nil
}
