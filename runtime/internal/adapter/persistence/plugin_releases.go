package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/frame/runtime/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ReleaseStore struct {
	frame       sqlite.Store
	db          *database
	mu          sync.Mutex
	projections map[framevalue.Digest]releaseProjection
}
type releaseProjection struct {
	declaration string
	release     plugin.Release
}

func newReleaseStore(db *database, frame sqlite.Store) *ReleaseStore {
	return &ReleaseStore{db: db, frame: frame, projections: make(map[framevalue.Digest]releaseProjection)}
}

func (s *ReleaseStore) Get(ctx context.Context, digest framevalue.Digest) (plugin.Release, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (plugin.Release, error) {
		var body string
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT declaration FROM plugin_releases WHERE digest=?`, digest.String()).Scan(&body)
		if errors.Is(err, sql.ErrNoRows) {
			return plugin.Release{}, plugin.ErrNotFound
		}
		if err != nil {
			return plugin.Release{}, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if projection, ok := s.projections[digest]; ok && projection.declaration == body {
			return projection.release, nil
		}
		var stored storedDeclaration
		if err := decodeStoredJSON([]byte(body), &stored); err != nil {
			return plugin.Release{}, fmt.Errorf("sqlite: decode release %s: %w", digest, err)
		}
		release, err := plugin.NewRelease(digest, stored.declaration())
		if err != nil {
			return plugin.Release{}, err
		}
		s.projections[digest] = releaseProjection{declaration: body, release: release}
		return release, nil
	})
}

func (s *ReleaseStore) record(ctx context.Context, release plugin.Release) error {
	body, err := encodeStoredJSON(storeDeclaration(release.Declaration()))
	if err != nil {
		return err
	}
	_, err = s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_releases(digest,declaration) VALUES(?,?) ON CONFLICT(digest) DO NOTHING`, release.Digest().String(), string(body))
	return err
}
