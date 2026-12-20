package persistence

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

type providerSelectionStore struct{ db *database }

func newProviderSelectionStore(db *database) *providerSelectionStore {
	return &providerSelectionStore{db: db}
}

func (s *providerSelectionStore) Get(ctx context.Context, role string) (plugin.ProviderSelection, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (plugin.ProviderSelection, bool, error) {
		var revision string
		var selected sql.NullString
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT revision,selected FROM plugin_provider_selections WHERE role=?`, role).Scan(&revision, &selected)
		if errors.Is(err, sql.ErrNoRows) {
			return plugin.ProviderSelection{}, false, nil
		}
		if err != nil {
			return plugin.ProviderSelection{}, false, err
		}
		value, err := restoreProviderSelection(role, revision, selected)
		return value, err == nil, err
	})
}

func (s *providerSelectionStore) List(ctx context.Context) ([]plugin.ProviderSelection, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]plugin.ProviderSelection, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT role,revision,selected FROM plugin_provider_selections ORDER BY role`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var result []plugin.ProviderSelection
		for rows.Next() {
			var role, revision string
			var selected sql.NullString
			if err := rows.Scan(&role, &revision, &selected); err != nil {
				return nil, err
			}
			value, err := restoreProviderSelection(role, revision, selected)
			if err != nil {
				return nil, err
			}
			result = append(result, value)
		}
		return result, rows.Err()
	})
}

func restoreProviderSelection(role, revision string, selected sql.NullString) (plugin.ProviderSelection, error) {
	record := plugin.SelectionRecord{Role: role, Revision: revision}
	if selected.Valid {
		var stored storedContributionSource
		if err := decodeStoredJSON([]byte(selected.String), &stored); err != nil {
			return plugin.ProviderSelection{}, err
		}
		source, err := stored.source()
		if err != nil {
			return plugin.ProviderSelection{}, err
		}
		record.ContributionSource = source
	}
	return plugin.NewProviderSelection(record)
}

func (s *providerSelectionStore) Save(ctx context.Context, selection plugin.ProviderSelection) error {
	if err := selection.Validate(); err != nil {
		return err
	}
	record := selection.Snapshot()
	var selected sql.NullString
	if record.Selected() {
		data, err := encodeStoredJSON(storeSource(record.ContributionSource))
		if err != nil {
			return err
		}
		selected = sql.NullString{String: string(data), Valid: true}
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_provider_selections(role,revision,selected) VALUES(?,?,?)
  ON CONFLICT(role) DO UPDATE SET revision=excluded.revision,selected=excluded.selected`, record.Role, record.Revision, selected)
		return err
	})
}
