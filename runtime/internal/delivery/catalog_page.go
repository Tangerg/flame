package delivery

import (
	"cmp"
	"slices"

	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// In-memory catalogs resume after a stable identity, even when an earlier
// entry has been removed. Database-backed collections page at the source.
func catalogPage[T any](rows []T, method Name, q protocol.PageQuery, filters []string, key func(T) string) (*protocol.Page[T], error) {
	size, err := pagination.PageSize(q.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	after, err := pagination.Decode(q.Cursor, string(method), filters)
	if err != nil {
		return nil, wirePageError(err)
	}
	if len(after) > 1 {
		return nil, wirePageError(pagination.ErrInvalidCursor)
	}
	slices.SortFunc(rows, func(a, b T) int { return cmp.Compare(key(a), key(b)) })
	if len(after) > 0 {
		i, found := slices.BinarySearchFunc(rows, after[0], func(entry T, id string) int { return cmp.Compare(key(entry), id) })
		if found {
			i++
		}
		rows = rows[i:]
	}
	page, err := pagination.PageOf(rows, size, string(method), filters, func(entry T) []string { return []string{key(entry)} })
	if err != nil {
		return nil, wirePageError(err)
	}
	return protocol.NewPageWithCursor(page.Rows, page.NextCursor), nil
}
