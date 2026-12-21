package delivery

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Freeze only the identities and their order. A later page must still use
// the current authorized projection and skip entries that left the catalog.
func catalogPage[T any](ctx context.Context, s *Handler, rows []T, method Name, q protocol.PageQuery, filters any, key func(T) string) (*protocol.Page[T], error) {
	size, err := pagination.PageSize(q.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	byID := make(map[string]T, len(rows))
	for _, row := range rows {
		id := key(row)
		if _, duplicate := byID[id]; duplicate {
			return nil, protocol.ErrInternal
		}
		byID[id] = row
	}
	ids, err := frozenPage(ctx, s, protocol.SessionKey{}, method, filters, q.Cursor, size, func() ([]string, error) {
		keys := make([]string, len(rows))
		for i, row := range rows {
			keys[i] = key(row)
		}
		// The connector orders server identities by origin and guidance
		// has a precedence order. Other catalogs use their public IDs.
		if method != MCPServersList && method != guidanceList {
			slices.Sort(keys)
		}
		return keys, nil
	})
	if err != nil {
		return nil, err
	}
	items := make([]T, 0, len(ids.Data))
	for _, id := range ids.Data {
		if row, ok := byID[id]; ok {
			items = append(items, row)
		}
	}
	return protocol.NewPageWithCursor(items, ids.NextCursor), nil
}
