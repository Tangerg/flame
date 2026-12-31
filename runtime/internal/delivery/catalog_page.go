package delivery

import (
	"context"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Freeze only the identities and their order. A later page must still use
// the current authorized projection and skip entries that left the catalog.
func catalogPage[T any](ctx context.Context, s *handler, rows []T, method Name, q protocol.PageQuery, filters any, key func(T) string) (*protocol.Page[T], error) {
	size, err := pagination.PageSize(q.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	byID := make(map[string]int, len(rows))
	for i, row := range rows {
		byID[key(row)] = i
	}
	if len(byID) != len(rows) {
		return nil, protocol.ErrInternal
	}
	ids, err := frozenPage(ctx, s, protocol.SessionKey{}, method, filters, q.Cursor, size, func() ([]string, error) {
		return slices.Sorted(maps.Keys(byID)), nil
	})
	if err != nil {
		return nil, err
	}
	items := make([]T, 0, len(ids.Data))
	for _, id := range ids.Data {
		if i, ok := byID[id]; ok {
			items = append(items, rows[i])
		}
	}
	return protocol.NewPageWithCursor(items, ids.NextCursor), nil
}
