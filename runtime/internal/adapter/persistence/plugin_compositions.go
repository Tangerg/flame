package persistence

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var compositionMembers = sqljson.New[[]plugin.BindingChoice]("members")

type compositionStore struct{ db *database }

func newCompositionStore(db *database) *compositionStore {
	return &compositionStore{db: db}
}

const selectCompositions = `SELECT reference,revision,members FROM plugin_compositions`

func (s *compositionStore) Get(ctx context.Context, reference string) (plugin.OrderedComposition, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (plugin.OrderedComposition, bool, error) {
		value, err := readComposition(s.db.connection(ctx).QueryRowContext(ctx, selectCompositions+` WHERE reference=?`, reference))
		if errors.Is(err, sql.ErrNoRows) {
			return plugin.OrderedComposition{}, false, nil
		}
		return value, err == nil, err
	})
}

func (s *compositionStore) List(ctx context.Context) ([]plugin.OrderedComposition, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]plugin.OrderedComposition, error) {
		values := []plugin.OrderedComposition{}
		err := s.db.eachRow(ctx, selectCompositions+` ORDER BY reference`, nil, func(row scanRow) error {
			value, err := readComposition(row)
			values = append(values, value)
			return err
		})
		return values, err
	})
}

func readComposition(row scanRow) (plugin.OrderedComposition, error) {
	var reference, revision string
	var members []plugin.BindingChoice
	if err := row.Scan(&reference, &revision, compositionMembers.Into(&members)); err != nil {
		return plugin.OrderedComposition{}, err
	}
	return plugin.NewOrderedComposition(reference, revision, members)
}

func (s *compositionStore) Save(ctx context.Context, value plugin.OrderedComposition) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO plugin_compositions(reference,revision,members) VALUES(?,?,?)
 ON CONFLICT(reference) DO UPDATE SET revision=excluded.revision,members=excluded.members`, value.ContractReference(), value.Revision(), compositionMembers.Of(value.Members()))
		return err
	})
}
