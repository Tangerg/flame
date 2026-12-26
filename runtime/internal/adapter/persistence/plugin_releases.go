package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	"github.com/Tangerg/frame/runtime/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	releaseDeclaration = sqljson.New[plugin.Declaration]("declaration")
	releaseInventory   = sqljson.New[plugin.Inventory]("inventory")
	releaseOmissions   = sqljson.New[plugin.Omissions]("omissions")
)

// The plugin protocol names a constraint because it decides what a declaration
// means, also where its shape is the same.
func pluginReleasesSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_releases (
            digest TEXT PRIMARY KEY CONSTRAINT "%s" CHECK (%s),
            %s,
            %s,
            %s
        )`, plugincontract.Protocol, digestCheck("digest"), releaseDeclaration.Definition(), releaseInventory.Definition(), releaseOmissions.Definition())
}

type ReleaseStore struct {
	frame    sqlite.Store
	db       *database
	mu       sync.Mutex
	admitted map[framevalue.Digest]plugin.Release
}

func newReleaseStore(db *database, frame sqlite.Store) *ReleaseStore {
	return &ReleaseStore{db: db, frame: frame, admitted: make(map[framevalue.Digest]plugin.Release)}
}

func (s *ReleaseStore) Get(ctx context.Context, digest framevalue.Digest) (plugin.Release, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (plugin.Release, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if release, found := s.admitted[digest]; found {
			// A transaction that did not commit takes its release back.
			var recorded bool
			err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM plugin_releases WHERE digest=?)`, digest.String()).Scan(&recorded)
			if err == nil && !recorded {
				err = plugin.ErrNotFound
			}
			if err != nil {
				return plugin.Release{}, err
			}
			return release, nil
		}
		var declaration plugin.Declaration
		var inventory plugin.Inventory
		var omissions plugin.Omissions
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT declaration,inventory,omissions FROM plugin_releases WHERE digest=?`, digest.String()).
			Scan(releaseDeclaration.Into(&declaration), releaseInventory.Into(&inventory), releaseOmissions.Into(&omissions))
		if errors.Is(err, sql.ErrNoRows) {
			return plugin.Release{}, plugin.ErrNotFound
		}
		if err != nil {
			return plugin.Release{}, fmt.Errorf("sqlite: read release %s: %w", digest, err)
		}
		release, err := plugin.NewRelease(digest, declaration, inventory, omissions)
		if err != nil {
			return plugin.Release{}, fmt.Errorf("sqlite: restore release %s: %w", digest, err)
		}
		s.admitted[digest] = release
		return release, nil
	})
}

func (s *ReleaseStore) record(ctx context.Context, release plugin.Release) error {
	_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_releases(digest,declaration,inventory,omissions) VALUES(?,?,?,?) ON CONFLICT(digest) DO NOTHING`,
		release.Digest().String(), releaseDeclaration.Of(release.Declaration()), releaseInventory.Of(release.Inventory()), releaseOmissions.Of(release.Omissions()))
	return err
}
