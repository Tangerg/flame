package persistence

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

type compositionStore struct{ db *database }

func newCompositionStore(db *database) *compositionStore {
	return &compositionStore{db: db}
}

func (s *compositionStore) Get(ctx context.Context, reference string) (plugin.OrderedComposition, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (plugin.OrderedComposition, bool, error) {
		var revision, encoded string
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT revision,members FROM plugin_compositions WHERE reference=?`, reference).Scan(&revision, &encoded)
		if errors.Is(err, sql.ErrNoRows) {
			return plugin.OrderedComposition{}, false, nil
		}
		if err != nil {
			return plugin.OrderedComposition{}, false, err
		}
		value, err := restoreComposition(reference, revision, encoded)
		return value, err == nil, err
	})
}

func (s *compositionStore) List(ctx context.Context) ([]plugin.OrderedComposition, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]plugin.OrderedComposition, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT reference,revision,members FROM plugin_compositions ORDER BY reference`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		values := []plugin.OrderedComposition{}
		for rows.Next() {
			var reference, revision, encoded string
			if err := rows.Scan(&reference, &revision, &encoded); err != nil {
				return nil, err
			}
			value, err := restoreComposition(reference, revision, encoded)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		return values, rows.Err()
	})
}

func restoreComposition(reference, revision, encoded string) (plugin.OrderedComposition, error) {
	var stored []storedContributionSource
	if err := decodeStoredJSON([]byte(encoded), &stored); err != nil {
		return plugin.OrderedComposition{}, err
	}
	members := make([]plugin.ContributionSource, len(stored))
	for i, m := range stored {
		source, err := m.source()
		if err != nil {
			return plugin.OrderedComposition{}, err
		}
		members[i] = source
	}
	return plugin.NewOrderedComposition(reference, revision, members)
}
func (s *compositionStore) Save(ctx context.Context, value plugin.OrderedComposition) error {
	members := value.Members()
	stored := make([]storedContributionSource, len(members))
	for i, m := range members {
		stored[i] = storeSource(m)
	}
	data, err := encodeStoredJSON(stored)
	if err != nil {
		return err
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_compositions(reference,revision,members) VALUES(?,?,?)
 ON CONFLICT(reference) DO UPDATE SET revision=excluded.revision,members=excluded.members`, value.ContractReference(), value.Revision(), string(data))
		return err
	})
}
