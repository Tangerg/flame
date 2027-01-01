package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

type store struct{ db framesqlite.Database }

const visibleProject = `project IN ('', ?)`

var storedSource = sqljson.New[knowledge.EntrySnapshot]("source")

func openStore(ctx context.Context, setup backend.Setup, path string) (*store, error) {
	source := storedSource.Definition() + `,
			body TEXT NOT NULL,
			id TEXT GENERATED ALWAYS AS (source ->> '$.id') STORED NOT NULL,
			project TEXT GENERATED ALWAYS AS (coalesce(source ->> '$.project','')) STORED,
			revision INTEGER GENERATED ALWAYS AS (source ->> '$.revision') STORED NOT NULL`
	db, err := pluginstorage.Open(ctx, setup, path,
		`CREATE TABLE IF NOT EXISTS documents (
			`+source+`,
			space TEXT GENERATED ALWAYS AS (source ->> '$.space') STORED NOT NULL,
			chunks INTEGER GENERATED ALWAYS AS (json_array_length(source, '$.chunkEnds')) STORED NOT NULL,
			vectors BLOB NOT NULL CHECK(length(vectors) > 0 AND length(vectors) % 4 = 0),
			UNIQUE(id)
		)`,
		`CREATE TABLE IF NOT EXISTS document_history (
			`+source+`,
			UNIQUE(id, revision)
		)`,
		// Retiring an identity prevents an old revision from matching a later reimport.
		`CREATE TABLE IF NOT EXISTS retired_documents (id TEXT PRIMARY KEY)`,
		researchSchema,
		methodSchema,
		workSchema,
	)
	if err != nil {
		return nil, err
	}
	return &store{db: db}, nil
}

// read returns the zero Document when the library has none of this identity.
func (s *store) read(ctx context.Context, id string) (document knowledge.Document, err error) {
	err = s.db.Read(ctx, func(reader framesqlite.Reader) error {
		document, err = scanDocument(reader.QueryRowContext(ctx, `SELECT source,body FROM documents WHERE id=?`, id).Scan)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return knowledge.Document{}, nil
	}
	return document, err
}

func (s *store) entry(ctx context.Context, id string) (knowledge.Entry, error) {
	row := s.db.Executor(ctx).QueryRowContext(ctx, `SELECT source FROM documents WHERE id=?`, id)
	entry, err := scanEntry(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return knowledge.Entry{}, nil
	}
	return entry, err
}

func scanEntry(scan func(...any) error, following ...any) (knowledge.Entry, error) {
	var snapshot knowledge.EntrySnapshot
	if err := scan(append([]any{storedSource.Into(&snapshot)}, following...)...); err != nil {
		return knowledge.Entry{}, err
	}
	entry, err := knowledge.RestoreEntry(snapshot)
	if err != nil {
		// An imported document is refused with the same errors. Here they are a defect.
		return knowledge.Entry{}, fmt.Errorf("knowledge base: restore document %q: %v", snapshot.ID, err)
	}
	return entry, nil
}

func scanDocument(scan func(...any) error) (knowledge.Document, error) {
	var body string
	entry, err := scanEntry(scan, &body)
	if err != nil {
		return knowledge.Document{}, err
	}
	document, err := entry.WithText(body)
	if err != nil {
		return knowledge.Document{}, fmt.Errorf("knowledge base: restore text of document %q: %v", entry.Header().ID, err)
	}
	return document, nil
}

func (s *store) hasDocuments(ctx context.Context, project string) (bool, error) {
	if _, err := identity.ParseOptionalProject(project); err != nil {
		return false, errInvalidProject
	}
	var found bool
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM documents WHERE `+visibleProject+`)`, project).Scan(&found)
	})
	return found, err
}

func readVisible(ctx context.Context, reader framesqlite.Reader, project, columns string, visit func(*sql.Rows) error) error {
	rows, err := reader.QueryContext(ctx, `SELECT `+columns+` FROM documents WHERE `+visibleProject+` ORDER BY id LIMIT ?`, project, knowledge.MaxDocuments+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	for count := 0; rows.Next(); count++ {
		if count == knowledge.MaxDocuments {
			return errors.New("knowledge base: stored document capacity exceeded")
		}
		if err := visit(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *store) summaries(ctx context.Context, project string) ([]knowledge.Summary, error) {
	if _, err := identity.ParseOptionalProject(project); err != nil {
		return nil, errInvalidProject
	}
	summaries := []knowledge.Summary{}
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		return readVisible(ctx, reader, project, "source", func(rows *sql.Rows) error {
			entry, err := scanEntry(rows.Scan)
			if err != nil {
				return err
			}
			summaries = append(summaries, entry.Summary())
			return nil
		})
	})
	return summaries, err
}

func (s *store) matches(ctx context.Context, project string, ranking *knowledge.Ranking) ([]knowledge.Match, error) {
	matches := []knowledge.Match{}
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		err := readVisible(ctx, reader, project, "id,space,chunks,vectors", func(rows *sql.Rows) error {
			var id, space string
			var chunks int
			var vectors pluginstorage.Vector
			if err := rows.Scan(&id, &space, &chunks, &vectors); err != nil {
				return err
			}
			return ranking.Add(id, space, chunks, vectors)
		})
		if err != nil {
			return err
		}
		sources := make(map[string]knowledge.Document)
		for hit := range ranking.Hits() {
			document, ok := sources[hit.ID]
			if !ok {
				document, err = scanDocument(reader.QueryRowContext(ctx, `SELECT source,body FROM documents WHERE id=?`, hit.ID).Scan)
				if err != nil {
					return err
				}
				sources[hit.ID] = document
			}
			match, err := document.Match(hit)
			if err != nil {
				return err
			}
			matches = append(matches, match)
		}
		return nil
	})
	return matches, err
}

func (s *store) indexTarget(ctx context.Context, id string, expected int64) (knowledge.Entry, error) {
	var current knowledge.Entry
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		current, err = s.entry(ctx, id)
		if err != nil || current.Exists() {
			return err
		}
		var retired bool
		connection := s.db.Executor(ctx)
		if err := connection.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM retired_documents WHERE id=?)`, id).Scan(&retired); err != nil {
			return err
		}
		if retired {
			return knowledge.ErrRetired
		}
		if expected != 0 {
			return nil
		}
		var count int
		if err := connection.QueryRowContext(ctx, `SELECT COUNT(*) FROM documents`).Scan(&count); err != nil {
			return err
		}
		if count >= knowledge.MaxDocuments {
			return knowledge.ErrCapacity
		}
		return nil
	})
	return current, err
}

func (s *store) prepareReplacement(ctx context.Context, expected int64, indexed knowledge.IndexedDraft) (pluginstorage.CommandPlan[knowledge.Header], error) {
	current, err := s.indexTarget(ctx, indexed.ID(), expected)
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	next, err := current.Replace(expected, indexed)
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	return s.planRevision(next, `INSERT OR REPLACE INTO documents(source,body,vectors) VALUES(?,?,?)`,
		storedSource.Of(next.Snapshot()), indexed.Text(), pluginstorage.Vector(indexed.Vectors()))
}

func (s *store) prepareMove(ctx context.Context, input wire.MoveInput) (pluginstorage.CommandPlan[knowledge.Header], error) {
	current, err := s.entry(ctx, input.ID)
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	next, err := current.Move(input.ExpectedRevision, input.Project, input.TargetProject)
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	return s.planRevision(next, `UPDATE documents SET source=? WHERE id=?`, storedSource.Of(next.Snapshot()), input.ID)
}

// planRevision retains the source that the next revision replaces.
func (s *store) planRevision(next knowledge.Entry, write string, arguments ...any) (pluginstorage.CommandPlan[knowledge.Header], error) {
	header := next.Header()
	return pluginstorage.NewCommandPlan(header, func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		if _, err := connection.ExecContext(ctx, `INSERT INTO document_history(source,body) SELECT source,body FROM documents WHERE id=?`, header.ID); err != nil {
			return err
		}
		_, err := connection.ExecContext(ctx, write, arguments...)
		return err
	})
}

func (s *store) prepareDeletion(ctx context.Context, id string, expected int64) (pluginstorage.CommandPlan[bool], error) {
	current, err := s.entry(ctx, id)
	if err != nil {
		return pluginstorage.CommandPlan[bool]{}, err
	}
	if err := current.CheckDeletion(expected); err != nil {
		return pluginstorage.CommandPlan[bool]{}, err
	}
	return pluginstorage.NewCommandPlan(true, func(ctx context.Context) error {
		connection := s.db.Executor(ctx)
		if _, err := connection.ExecContext(ctx, `INSERT INTO retired_documents(id) VALUES(?)`, id); err != nil {
			return err
		}
		if _, err := connection.ExecContext(ctx, `DELETE FROM document_history WHERE id=?`, id); err != nil {
			return err
		}
		_, err := connection.ExecContext(ctx, `DELETE FROM documents WHERE id=?`, id)
		return err
	})
}
