package persistence

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	installationSource = sqljson.New[plugin.PackageSource]("source")
	stagedSource       = sqljson.New[plugin.PackageSource]("staged_source").OrNull()
)

// Frame keeps an installation's configuration without knowing its shape.
func pluginInstallationsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_installations (
            id TEXT PRIMARY KEY CONSTRAINT "configuration %s" CHECK (%s),
            version TEXT NOT NULL CHECK (version <> ''),
            %s,
            selected_digest TEXT NOT NULL REFERENCES plugin_releases(digest),
            staged_digest TEXT REFERENCES plugin_releases(digest) CHECK (staged_digest IS NOT selected_digest),
            %s,
            management TEXT NOT NULL CHECK (management IN ('manual','distribution')),
            follow_catalog TEXT NOT NULL DEFAULT '' CHECK (follow_catalog = '' OR management = 'manual'),
            enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
            CHECK ((staged_source IS NULL) = (staged_digest IS NULL))
        )`, sqljson.Shape[plugins.FrameworkConfiguration](), installationIDCheck("id"), installationSource.Definition(), stagedSource.Definition())
}

type InstallationStore struct {
	db       *database
	releases *ReleaseStore
}

func newInstallationStore(releases *ReleaseStore) *InstallationStore {
	return &InstallationStore{db: releases.db, releases: releases}
}

const installationRows = `SELECT i.id,i.version,i.source,i.selected_digest,i.staged_digest,i.staged_source,i.enabled,i.management,i.follow_catalog
 FROM plugin_installations i`

type storedInstallation struct {
	plugin.Record
	version       string
	management    plugin.Management
	followCatalog string
}

func (s *InstallationStore) ReadSnapshot(ctx context.Context, read func(context.Context) error) error {
	return s.db.read(ctx, read)
}

func (s *InstallationStore) List(ctx context.Context) ([]plugin.Snapshot, error) {
	var result []plugin.Snapshot
	err := s.db.read(ctx, func(ctx context.Context) error {
		records, err := s.records(ctx, installationRows+` ORDER BY i.id`)
		if err != nil {
			return err
		}
		for _, record := range records {
			installation, err := s.restore(ctx, record)
			if err != nil {
				return err
			}
			result = append(result, installation)
		}
		return nil
	})
	return result, err
}

func (s *InstallationStore) Get(ctx context.Context, id identity.InstallationID) (plugin.Snapshot, bool, error) {
	var result plugin.Snapshot
	found := false
	err := s.db.read(ctx, func(ctx context.Context) error {
		records, err := s.records(ctx, installationRows+` WHERE i.id=?`, id.String())
		if err != nil {
			return err
		}
		if len(records) == 0 {
			return nil
		}
		result, err = s.restore(ctx, records[0])
		found = err == nil
		return err
	})
	if err != nil {
		return plugin.Snapshot{}, false, err
	}
	return result, found, nil
}

func (s *InstallationStore) records(ctx context.Context, query string, args ...any) ([]storedInstallation, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]storedInstallation, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var result []storedInstallation
		for rows.Next() {
			var record storedInstallation
			var id, selected string
			var staged sql.NullString
			var stagedFrom *plugin.PackageSource
			if err := rows.Scan(&id, &record.version, installationSource.Into(&record.Source), &selected, &staged, stagedSource.Into(&stagedFrom),
				&record.Enabled, &record.management, &record.followCatalog); err != nil {
				return nil, fmt.Errorf("persistence: read installation: %w", err)
			}
			if record.ID, err = identity.ParseInstallation(id); err != nil {
				return nil, fmt.Errorf("persistence: decode installation identity: %w", err)
			}
			if record.Selected, err = framevalue.ParseDigest(selected); err != nil {
				return nil, fmt.Errorf("persistence: decode selected release: %w", err)
			}
			if staged.Valid {
				digest, err := framevalue.ParseDigest(staged.String)
				if err != nil {
					return nil, fmt.Errorf("persistence: decode staged release: %w", err)
				}
				record.Staged = &plugin.StagedPackage{Digest: digest, Source: *stagedFrom}
			}
			result = append(result, record)
		}
		return result, rows.Err()
	})
}

func (s *InstallationStore) installationValues(ctx context.Context, id string) (map[string]string, error) {
	rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT input_id,value FROM plugin_installation_values WHERE installation_id=?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var input, value string
		if err := rows.Scan(&input, &value); err != nil {
			return nil, err
		}
		values[input] = value
	}
	return values, rows.Err()
}

func (s *InstallationStore) disabledSkills(ctx context.Context, id string) ([]string, error) {
	rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT name FROM plugin_installation_disabled_skills WHERE installation_id=? ORDER BY name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (s *InstallationStore) restore(ctx context.Context, stored storedInstallation) (plugin.Snapshot, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (plugin.Snapshot, error) {
		record := stored.Record
		id := record.ID.String()
		var err error
		if record.Values, err = s.installationValues(ctx, id); err != nil {
			return plugin.Snapshot{}, err
		}
		if record.DisabledSkills, err = s.disabledSkills(ctx, id); err != nil {
			return plugin.Snapshot{}, err
		}
		selected, err := s.releases.Get(ctx, record.Selected)
		if err != nil {
			return plugin.Snapshot{}, fmt.Errorf("persistence: read installation %s selected release: %w", id, err)
		}
		var staged *plugin.Release
		if record.Staged != nil {
			candidate, err := s.releases.Get(ctx, record.Staged.Digest)
			if err != nil {
				return plugin.Snapshot{}, fmt.Errorf("persistence: read installation %s staged release: %w", id, err)
			}
			staged = &candidate
		}
		installation, err := plugin.Restore(record, selected, staged)
		if err != nil {
			return plugin.Snapshot{}, fmt.Errorf("persistence: restore installation %s: %w", id, err)
		}
		snapshot := plugin.Snapshot{Version: stored.version, Installation: installation, Selected: selected, Staged: staged, Management: stored.management, FollowCatalog: stored.followCatalog}
		if err := snapshot.CheckManagement(stored.management); err != nil {
			return plugin.Snapshot{}, fmt.Errorf("persistence: restore release management: %w", err)
		}
		return snapshot, nil
	})
}

func (s *InstallationStore) SaveManagement(ctx context.Context, id identity.InstallationID, expected string, mode plugin.Management) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		return installationUpdated(s.db.connection(ctx).ExecContext(ctx, `UPDATE plugin_installations SET management=?, version=? WHERE id=? AND version=?`, mode, rand.Text(), id.String(), expected))
	})
}

func (s *InstallationStore) SaveReleaseTracking(ctx context.Context, id identity.InstallationID, expected, catalog string) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		return installationUpdated(s.db.connection(ctx).ExecContext(ctx, `UPDATE plugin_installations SET follow_catalog=?, version=? WHERE id=? AND version=?`, catalog, rand.Text(), id.String(), expected))
	})
}

func (s *InstallationStore) projectRecord(ctx context.Context, record plugin.Record, selectedBefore *framevalue.Digest, intent plugins.InstallationIntent) error {
	id := record.ID.String()
	return s.db.write(ctx, func(ctx context.Context) error {
		db := s.db.connection(ctx)
		if err := projectInstallationRow(ctx, db, record, selectedBefore, intent); err != nil {
			return err
		}
		for _, table := range []string{"plugin_installation_values", "plugin_installation_disabled_skills"} {
			if _, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE installation_id=?`, id); err != nil {
				return err
			}
		}
		for input, value := range record.Values {
			if _, err := db.ExecContext(ctx, `INSERT INTO plugin_installation_values(installation_id,input_id,value) VALUES(?,?,?)`, id, input, value); err != nil {
				return err
			}
		}
		for _, name := range record.DisabledSkills {
			if _, err := db.ExecContext(ctx, `INSERT INTO plugin_installation_disabled_skills(installation_id,name) VALUES(?,?)`, id, name); err != nil {
				return err
			}
		}
		return nil
	})
}

func projectInstallationRow(ctx context.Context, db framesqlite.Executor, record plugin.Record, selectedBefore *framevalue.Digest, intent plugins.InstallationIntent) error {
	id, selected, expected := record.ID.String(), record.Selected.String(), intent.ExpectedVersion
	source, version := installationSource.Of(record.Source), rand.Text()
	switch {
	case selectedBefore == nil:
		_, err := db.ExecContext(ctx, `INSERT INTO plugin_installations(id,version,source,selected_digest,enabled,management) VALUES(?,?,?,?,?,?)`, id, version, source, selected, record.Enabled, intent.Management)
		return err
	case *selectedBefore == record.Selected:
		return installationUpdated(db.ExecContext(ctx, `UPDATE plugin_installations SET version=?,enabled=? WHERE id=? AND version=? AND selected_digest=?`, version, record.Enabled, id, expected, selected))
	default:
		return installationUpdated(db.ExecContext(ctx, `UPDATE plugin_installations SET version=?,source=?,selected_digest=?,staged_digest=NULL,staged_source=NULL,follow_catalog=?,management=?
            WHERE id=? AND version=? AND selected_digest=?`, version, source, selected, intent.FollowCatalog, intent.Management, id, expected, selectedBefore.String()))
	}
}

func installationUpdated(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed != 1 {
		return plugin.ErrVersionConflict
	}
	return err
}

func (s *InstallationStore) ReceivedPackages(ctx context.Context) ([]string, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]string, error) {
		var names []string
		err := s.db.eachRow(ctx, `SELECT name FROM plugin_distribution_packages ORDER BY name`, nil, func(row scanRow) error {
			var name string
			err := row.Scan(&name)
			names = append(names, name)
			return err
		})
		return names, err
	})
}

func (s *InstallationStore) MarkReceived(ctx context.Context, names []string) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		for _, name := range names {
			if _, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_distribution_packages(name) VALUES(?)`, name); err != nil {
				return err
			}
		}
		return nil
	})
}

// SaveStaged clears the slot when candidate is nil.
func (s *InstallationStore) SaveStaged(ctx context.Context, id identity.InstallationID, expected string, candidate *plugin.StagedRelease) error {
	var digest sql.NullString
	var source *plugin.PackageSource
	if candidate != nil {
		digest, source = sql.NullString{String: candidate.Digest().String(), Valid: true}, new(candidate.Source())
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		if candidate != nil {
			if err := s.releases.record(ctx, candidate.Release()); err != nil {
				return err
			}
		}
		return installationUpdated(s.db.connection(ctx).ExecContext(ctx, `UPDATE plugin_installations SET version=?,staged_digest=?,staged_source=? WHERE id=? AND version=?`,
			rand.Text(), digest, stagedSource.Of(source), id.String(), expected))
	})
}
