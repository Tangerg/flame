package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

type store struct{ db framesqlite.Database }

var storedContent = sqljson.New[capture.Content]("content")

func openStore(ctx context.Context, setup backend.Setup, data string) (*store, error) {
	db, err := framesqlite.OpenSchema(ctx, filepath.Join(data, "pages.db"), []string{
		`CREATE TABLE IF NOT EXISTS snapshots (position INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, ` + storedContent.Definition() + `)`,
	})
	if err != nil {
		return nil, err
	}
	if err := setup.Cleanup("web snapshots", db.Close); err != nil {
		return nil, err
	}
	return &store{db: db}, nil
}

func (s *store) read(ctx context.Context, id string) (capture.Document, error) {
	var content capture.Content
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT content FROM snapshots WHERE id=?`, id).Scan(storedContent.Into(&content))
	})
	if errors.Is(err, sql.ErrNoRows) {
		return capture.Document{}, capture.ErrNotFound
	}
	if err != nil {
		return capture.Document{}, err
	}
	document, err := capture.NewDocument(content)
	if err != nil {
		// A fetched page is refused with the same errors. Here they are a defect.
		return capture.Document{}, fmt.Errorf("web: restore snapshot %s: %v", id, err)
	}
	if document.ID() != id {
		return capture.Document{}, fmt.Errorf("web: snapshot %s holds another content", id)
	}
	return document, nil
}

// capture keeps a page as the newest one, also when it was kept before.
func (s *store) capture(ctx context.Context, content capture.Content) (capture.Document, error) {
	document, err := capture.NewDocument(content)
	if err != nil {
		return capture.Document{}, err
	}
	return document, s.db.RunInTx(ctx, func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		if _, err := connection.ExecContext(ctx, `INSERT OR REPLACE INTO snapshots(id,content) VALUES(?,?)`, document.ID(), storedContent.Of(content)); err != nil {
			return err
		}
		_, err := connection.ExecContext(ctx, `DELETE FROM snapshots WHERE position IN (
			SELECT position FROM (
				SELECT position, row_number() OVER newest AS rank, sum(octet_length(content)) OVER newest AS bytes
				FROM snapshots WINDOW newest AS (ORDER BY position DESC)
			) WHERE rank>? OR bytes>?
		)`, capture.MaxDocuments, capture.MaxArchiveBytes)
		return err
	})
}
