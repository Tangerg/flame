package persistence

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type InstallationStore struct {
	db       *database
	releases *ReleaseStore
}

func newInstallationStore(releases *ReleaseStore) *InstallationStore {
	return &InstallationStore{db: releases.db, releases: releases}
}

const (
	disabledServer   = "server"
	disabledSkill    = "skill"
	installationRows = `SELECT i.id,i.source,i.selected_digest,i.staged_digest,i.enabled,COALESCE(t.catalog,'')
		FROM plugin_installations i LEFT JOIN plugin_release_tracking t ON t.installation_id=i.id`
)

type storedInstallation struct {
	plugin.Record
	followCatalog string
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
			if err := rows.Scan(&id, &record.Source, &selected, &staged, &record.Enabled, &record.followCatalog); err != nil {
				return nil, err
			}
			if record.ID, err = identity.ParseInstallation(id); err != nil {
				return nil, fmt.Errorf("sqlite: decode installation identity: %w", err)
			}
			if record.Selected, err = framevalue.ParseDigest(selected); err != nil {
				return nil, fmt.Errorf("sqlite: decode selected release: %w", err)
			}
			if staged.Valid {
				digest, err := framevalue.ParseDigest(staged.String)
				if err != nil {
					return nil, fmt.Errorf("sqlite: decode staged release: %w", err)
				}
				record.Staged = &digest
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

func (s *InstallationStore) restoreDisabled(ctx context.Context, record *plugin.Record) error {
	id := record.ID.String()
	rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT kind,name FROM plugin_installation_disabled WHERE installation_id=? ORDER BY kind,name`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, name string
		if err := rows.Scan(&kind, &name); err != nil {
			return err
		}
		switch kind {
		case disabledServer:
			server, err := mcpserver.ParseServerName(name)
			if err != nil {
				return fmt.Errorf("sqlite: installation %s disabled server: %w", id, err)
			}
			record.DisabledServers = append(record.DisabledServers, server)
		case disabledSkill:
			record.DisabledSkills = append(record.DisabledSkills, name)
		default:
			return fmt.Errorf("sqlite: installation %s disabled component kind %q", id, kind)
		}
	}
	return rows.Err()
}

func (s *InstallationStore) restore(ctx context.Context, stored storedInstallation) (plugin.Snapshot, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (plugin.Snapshot, error) {
		record := stored.Record
		id := record.ID.String()
		var err error
		if record.Values, err = s.installationValues(ctx, id); err != nil {
			return plugin.Snapshot{}, err
		}
		if err := s.restoreDisabled(ctx, &record); err != nil {
			return plugin.Snapshot{}, err
		}
		selected, err := s.releases.Get(ctx, record.Selected)
		if err != nil {
			return plugin.Snapshot{}, fmt.Errorf("sqlite: read installation %s selected release: %w", id, err)
		}
		var staged *plugin.Release
		if record.Staged != nil {
			candidate, err := s.releases.Get(ctx, *record.Staged)
			if err != nil {
				return plugin.Snapshot{}, fmt.Errorf("sqlite: read installation %s staged release: %w", id, err)
			}
			staged = &candidate
		}
		installation, err := plugin.Restore(record, selected, staged)
		if err != nil {
			return plugin.Snapshot{}, fmt.Errorf("sqlite: restore installation %s: %w", id, err)
		}
		return plugin.Snapshot{Installation: installation, Selected: selected, Staged: staged, FollowCatalog: stored.followCatalog}, nil
	})
}

func (s *InstallationStore) SaveReleaseTracking(ctx context.Context, id identity.InstallationID, catalog string) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		db := s.db.connection(ctx)
		if catalog == "" {
			_, err := db.ExecContext(ctx, `DELETE FROM plugin_release_tracking WHERE installation_id=?`, id.String())
			return err
		}
		_, err := db.ExecContext(ctx, `INSERT INTO plugin_release_tracking(installation_id,catalog) VALUES(?,?)
			ON CONFLICT(installation_id) DO UPDATE SET catalog=excluded.catalog`, id.String(), catalog)
		return err
	})
}

func (s *InstallationStore) projectRecord(ctx context.Context, record plugin.Record, selectedBefore *framevalue.Digest) error {
	id := record.ID.String()
	return s.db.write(ctx, func(ctx context.Context) error {
		db := s.db.connection(ctx)
		if err := projectInstallationRow(ctx, db, record, selectedBefore); err != nil {
			return err
		}
		for _, table := range []string{"plugin_installation_values", "plugin_installation_disabled"} {
			if _, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE installation_id=?`, id); err != nil {
				return err
			}
		}
		for input, value := range record.Values {
			if _, err := db.ExecContext(ctx, `INSERT INTO plugin_installation_values(installation_id,input_id,value) VALUES(?,?,?)`, id, input, value); err != nil {
				return err
			}
		}
		disabledServers := make([]string, 0, len(record.DisabledServers))
		for _, name := range record.DisabledServers {
			disabledServers = append(disabledServers, name.String())
		}
		for kind, names := range map[string][]string{disabledServer: disabledServers, disabledSkill: record.DisabledSkills} {
			for _, name := range names {
				if _, err := db.ExecContext(ctx, `INSERT INTO plugin_installation_disabled(installation_id,kind,name) VALUES(?,?,?)`, id, kind, name); err != nil {
					return err
				}
			}
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM mcp_sources WHERE installation_id=? AND name NOT IN (SELECT name FROM plugin_release_servers WHERE digest=?)`, id, record.Selected.String()); err != nil {
			return err
		}
		_, err := db.ExecContext(ctx, `INSERT INTO mcp_sources(origin, installation_id, name) SELECT ?, ?, name FROM plugin_release_servers WHERE digest=?
		 ON CONFLICT(installation_id, name) WHERE origin = '`+string(mcpserver.OriginInstallation)+`' DO NOTHING`, string(mcpserver.OriginInstallation), id, record.Selected.String())
		return err
	})
}

func projectInstallationRow(ctx context.Context, db framesqlite.Executor, record plugin.Record, selectedBefore *framevalue.Digest) error {
	id, selected := record.ID.String(), record.Selected.String()
	var result sql.Result
	var err error
	switch {
	case selectedBefore == nil:
		_, err = db.ExecContext(ctx, `INSERT INTO plugin_installations(id,source,selected_digest,enabled) VALUES(?,?,?,?)`, id, record.Source, selected, record.Enabled)
		return err
	case *selectedBefore == record.Selected:
		result, err = db.ExecContext(ctx, `UPDATE plugin_installations SET source=?,enabled=? WHERE id=? AND selected_digest=?`, record.Source, record.Enabled, id, selected)
	default:
		result, err = db.ExecContext(ctx, `UPDATE plugin_installations SET source=?,selected_digest=?,staged_digest=NULL,enabled=?
			WHERE id=? AND selected_digest=? AND staged_digest=?`, record.Source, selected, record.Enabled, id, selectedBefore.String(), selected)
	}
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed != 1 {
		return plugin.ErrStale
	}
	return err
}

func (s *InstallationStore) Initialized(ctx context.Context) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (bool, error) {
		var initialized bool
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM plugin_initialization WHERE id=1)`).Scan(&initialized)
		return initialized, err
	})
}

func (s *InstallationStore) MarkInitialized(ctx context.Context) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_initialization(id) VALUES(1) ON CONFLICT(id) DO NOTHING`)
		return err
	})
}

func (s *InstallationStore) Stage(ctx context.Context, candidate plugin.StagedRelease) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		if err := s.releases.record(ctx, candidate.Release()); err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `UPDATE plugin_installations SET staged_digest=? WHERE id=?`, candidate.Digest().String(), candidate.InstallationID().String())
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err == nil && changed != 1 {
			return plugin.ErrNotFound
		}
		return err
	})
}
