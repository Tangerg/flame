package main

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s *store) readSource(ctx context.Context, project, id string, revision int64) (source knowledge.Document, err error) {
	err = s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		_, source, err = s.resolveSource(ctx, project, id, revision)
		return err
	})
	return source, err
}

// The visible current document grants access to its retained content. A
// historical revision from a different Project does not inherit that grant.
func (s *store) resolveSource(ctx context.Context, project, id string, revision int64) (current, source knowledge.Document, err error) {
	if _, err := identity.ParseOptionalProject(project); err != nil {
		return current, source, errInvalidProject
	}
	connection := s.db.Executor(ctx)
	current, err = scanDocument(connection.QueryRowContext(ctx, `SELECT source,body FROM documents WHERE id=? AND `+visibleProject, id, project).Scan)
	source = current
	if err == nil && revision != 0 && revision != current.Header().Revision {
		source, err = scanDocument(connection.QueryRowContext(ctx, `SELECT source,body FROM document_history WHERE id=? AND revision=? AND `+visibleProject, id, revision, project).Scan)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return current, source, knowledge.ErrNotFound
	}
	return current, source, err
}
