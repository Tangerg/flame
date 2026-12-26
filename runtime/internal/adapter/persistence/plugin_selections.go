package persistence

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var providerChoice = sqljson.New[plugin.BindingChoice]("choice").OrNull()

type providerSelectionStore struct{ db *database }

func newProviderSelectionStore(db *database) *providerSelectionStore {
	return &providerSelectionStore{db: db}
}

const selectProviderSelections = `SELECT role,revision,choice FROM plugin_provider_selections`

func (s *providerSelectionStore) Get(ctx context.Context, role string) (plugin.ProviderSelection, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (plugin.ProviderSelection, bool, error) {
		value, err := readProviderSelection(s.db.connection(ctx).QueryRowContext(ctx, selectProviderSelections+` WHERE role=?`, role))
		if errors.Is(err, sql.ErrNoRows) {
			return plugin.ProviderSelection{}, false, nil
		}
		return value, err == nil, err
	})
}

func (s *providerSelectionStore) List(ctx context.Context) ([]plugin.ProviderSelection, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]plugin.ProviderSelection, error) {
		var result []plugin.ProviderSelection
		err := s.db.eachRow(ctx, selectProviderSelections+` ORDER BY role`, nil, func(row scanRow) error {
			value, err := readProviderSelection(row)
			result = append(result, value)
			return err
		})
		return result, err
	})
}

func readProviderSelection(row scanRow) (plugin.ProviderSelection, error) {
	var record plugin.SelectionRecord
	var choice *plugin.BindingChoice
	if err := row.Scan(&record.Role, &record.Revision, providerChoice.Into(&choice)); err != nil {
		return plugin.ProviderSelection{}, err
	}
	if choice != nil {
		record.Choice = *choice
	}
	return plugin.NewProviderSelection(record)
}

func (s *providerSelectionStore) Save(ctx context.Context, selection plugin.ProviderSelection) error {
	if err := selection.Validate(); err != nil {
		return err
	}
	record := selection.Snapshot()
	var choice *plugin.BindingChoice
	if record.Selected() {
		choice = &record.Choice
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_provider_selections(role,revision,choice) VALUES(?,?,?)
  ON CONFLICT(role) DO UPDATE SET revision=excluded.revision,choice=excluded.choice`, record.Role, record.Revision, providerChoice.Of(choice))
		return err
	})
}
