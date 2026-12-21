package main

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
)

type store struct{ db sqlite.Database }

var errStoredDocument = errors.New("knowledge base: invalid stored document")

const visibleProject = `project IN ('', ?)`

func openStore(ctx context.Context, path string) (*store, error) {
	db, err := sqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		`CREATE TABLE IF NOT EXISTS document_history (id TEXT NOT NULL, revision INTEGER NOT NULL, source TEXT NOT NULL CHECK(json_valid(source)), PRIMARY KEY(id, revision))`,
		researchSchema,
		methodSchema,
		workSchema,
		`CREATE TABLE IF NOT EXISTS documents (
			id TEXT PRIMARY KEY,
			source TEXT NOT NULL CHECK(json_valid(source)),
			project TEXT GENERATED ALWAYS AS (coalesce(json_extract(source,'$.content.project'),'')) STORED,
			vectors TEXT NOT NULL CHECK(json_valid(vectors))
		)`,
		// Retiring an identity prevents an old revision from matching a later reimport.
		`CREATE TABLE IF NOT EXISTS retired_documents (id TEXT PRIMARY KEY)`,
	})
	if err != nil {
		return nil, err
	}
	return &store{db: db}, nil
}

func (s *store) read(ctx context.Context, id string) (document knowledge.Document, err error) {
	err = s.db.Read(ctx, func(reader sqlite.Reader) error {
		document, err = scanDocument(id, reader.QueryRowContext(ctx, `SELECT source FROM documents WHERE id=?`, id))
		return err
	})
	return document, err
}

func scanDocument(id string, row *sqlite.Row) (knowledge.Document, error) {
	var raw string
	err := row.Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return knowledge.Document{}, nil
	}
	if err != nil {
		return knowledge.Document{}, err
	}
	return decodeDocument(id, raw)
}

func decodeDocument(id, raw string) (knowledge.Document, error) {
	var snapshot knowledge.SourceSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot, json.RejectUnknownMembers(true)); err != nil {
		return knowledge.Document{}, errors.Join(errStoredDocument, err)
	}
	if snapshot.Content.ID != id {
		return knowledge.Document{}, errStoredDocument
	}
	document, err := knowledge.RestoreSource(snapshot)
	if err != nil {
		return knowledge.Document{}, errors.Join(errStoredDocument, err)
	}
	return document, nil
}

func readVisible[T any](ctx context.Context, s *store, project, columns string, scan func(*sql.Rows) (T, error)) ([]T, error) {
	if _, err := identity.ParseOptionalProject(project); err != nil {
		return nil, errInvalidProject
	}
	documents := make([]T, 0)
	err := s.db.Read(ctx, func(reader sqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, `SELECT `+columns+` FROM documents WHERE `+visibleProject+` ORDER BY id LIMIT ?`, project, knowledge.MaxDocuments+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			document, err := scan(rows)
			if err != nil {
				return err
			}
			documents = append(documents, document)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if len(documents) > knowledge.MaxDocuments {
		return nil, errors.New("knowledge base: stored document capacity exceeded")
	}
	return documents, nil
}

func (s *store) summaries(ctx context.Context, project string) ([]knowledge.Summary, error) {
	return readVisible(ctx, s, project, "id,source", func(rows *sql.Rows) (knowledge.Summary, error) {
		var id, source string
		if err := rows.Scan(&id, &source); err != nil {
			return knowledge.Summary{}, err
		}
		document, err := decodeDocument(id, source)
		if err != nil {
			return knowledge.Summary{}, err
		}
		return document.Summary(), nil
	})
}

func (s *store) indexedDocuments(ctx context.Context, project string) ([]knowledge.IndexedDocument, error) {
	return readVisible(ctx, s, project, "id,source,vectors", func(rows *sql.Rows) (knowledge.IndexedDocument, error) {
		var id, source string
		var raw []byte
		if err := rows.Scan(&id, &source, &raw); err != nil {
			return knowledge.IndexedDocument{}, err
		}
		document, err := decodeDocument(id, source)
		if err != nil {
			return knowledge.IndexedDocument{}, err
		}
		var vectors [][]float32
		if err := json.Unmarshal(raw, &vectors); err != nil {
			return knowledge.IndexedDocument{}, errors.Join(errStoredDocument, err)
		}
		indexed, err := document.WithVectors(vectors)
		if err != nil {
			return knowledge.IndexedDocument{}, errors.Join(errStoredDocument, err)
		}
		return indexed, nil
	})
}

func (s *store) indexTarget(ctx context.Context, id string, expected int64) (knowledge.Document, error) {
	var current knowledge.Document
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		current, err = s.read(ctx, id)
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
	vectors, err := json.Marshal(indexed.Vectors())
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	return s.prepareSourceWrite(current, next, func(ctx context.Context, source string) error {
		_, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO documents(id,source,vectors) VALUES(?,?,?)
			ON CONFLICT(id) DO UPDATE SET source=excluded.source,vectors=excluded.vectors`, indexed.ID(), source, string(vectors))
		return err
	})
}

func (s *store) prepareMove(ctx context.Context, input wire.MoveInput) (pluginstorage.CommandPlan[knowledge.Header], error) {
	current, err := s.read(ctx, input.ID)
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	next, err := current.Move(input.ExpectedRevision, input.Project, input.TargetProject)
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	return s.prepareSourceWrite(current, next, func(ctx context.Context, source string) error {
		_, err := s.db.Executor(ctx).ExecContext(ctx, `UPDATE documents SET source=? WHERE id=?`, source, input.ID)
		return err
	})
}

func (s *store) prepareSourceWrite(current, next knowledge.Document, write func(context.Context, string) error) (pluginstorage.CommandPlan[knowledge.Header], error) {
	encoded, err := json.Marshal(next.SourceSnapshot())
	if err != nil {
		return pluginstorage.CommandPlan[knowledge.Header]{}, err
	}
	return pluginstorage.NewCommandPlan(next.Header(), func(ctx context.Context) error {
		if err := s.retainSource(ctx, current); err != nil {
			return err
		}
		return write(ctx, string(encoded))
	})
}

func (s *store) prepareDeletion(ctx context.Context, id string, expected int64) (pluginstorage.CommandPlan[bool], error) {
	current, err := s.read(ctx, id)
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
