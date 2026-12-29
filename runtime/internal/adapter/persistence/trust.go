package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
)

type trustStore struct{ db *database }

func newTrustStore(db *database) *trustStore {
	return &trustStore{db: db}
}

func (t *trustStore) Read(ctx context.Context, repositoryID string) (hooks.Grant, error) {
	return scopedValue(ctx, t.db.read, func(ctx context.Context) (hooks.Grant, error) {
		var grant hooks.Grant
		err := t.db.connection(ctx).QueryRowContext(ctx, `SELECT revision,configuration FROM hook_grants WHERE repository_id=?`, repositoryID).Scan(&grant.Revision, &grant.Configuration)
		if errors.Is(err, sql.ErrNoRows) {
			return hooks.Grant{}, nil
		}
		if err != nil {
			return hooks.Grant{}, fmt.Errorf("persistence: read hook grant: %w", err)
		}
		return grant, nil
	})
}

func (t *trustStore) Replace(ctx context.Context, repositoryID, revision, configuration string) (hooks.Grant, error) {
	return scopedValue(ctx, t.db.write, func(ctx context.Context) (hooks.Grant, error) {
		var saved hooks.Grant
		var row scanRow
		if revision == "" {
			row = t.db.connection(ctx).QueryRowContext(ctx, `INSERT INTO hook_grants(repository_id,revision,configuration) VALUES(?,lower(hex(randomblob(16))),?) ON CONFLICT DO NOTHING RETURNING revision,configuration`, repositoryID, configuration)
		} else {
			row = t.db.connection(ctx).QueryRowContext(ctx, `UPDATE hook_grants SET revision=lower(hex(randomblob(16))),configuration=? WHERE repository_id=? AND revision=? RETURNING revision,configuration`, configuration, repositoryID, revision)
		}
		err := row.Scan(&saved.Revision, &saved.Configuration)
		if errors.Is(err, sql.ErrNoRows) {
			return hooks.Grant{}, hooks.ErrChanged
		}
		if err != nil {
			return hooks.Grant{}, fmt.Errorf("persistence: write hook grant: %w", err)
		}
		return saved, nil
	})
}
