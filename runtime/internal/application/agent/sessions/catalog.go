package sessions

import (
	"context"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type CatalogFilter struct {
	Search         string
	IDPrefix       string
	WorkspaceID    string
	Project        identity.ProjectID
	Favorite       *bool
	Activity       Activity
	HasFailedChild *bool
}

func (f CatalogFilter) cursorIdentity() []string {
	boolean := func(value *bool) string {
		if value == nil {
			return ""
		}
		return strconv.FormatBool(*value)
	}
	return []string{f.Search, f.IDPrefix, f.WorkspaceID, f.Project.String(), boolean(f.Favorite), string(f.Activity), boolean(f.HasFailedChild)}
}

type CatalogRead struct {
	CatalogFilter
	Through int64
	After   *CatalogAnchor
	Limit   int
}

type CatalogAnchor struct {
	Favorite       bool
	LastActivityAt time.Time
	ID             identity.SessionID
}

func (e CatalogEntry) anchor() *CatalogAnchor {
	return &CatalogAnchor{e.Preferences.Favorite, e.LastActivityAt, e.Session.ID()}
}

const catalogNamespace = "sessions"
const catalogKeySize = 4

func (a *CatalogAnchor) key(through int64) []string {
	key := [catalogKeySize]string{
		strconv.FormatBool(a.Favorite), strconv.FormatInt(a.LastActivityAt.UnixNano(), 10),
		a.ID.String(), strconv.FormatInt(through, 10),
	}
	return key[:]
}

func (c *Coordinator) catalogPosition(ctx context.Context, key []string) (*CatalogAnchor, int64, error) {
	if len(key) == 0 {
		through, err := c.sessions.CatalogVersion(ctx)
		return nil, through, err
	}
	if len(key) != catalogKeySize {
		return nil, 0, pagination.ErrInvalidCursor
	}
	favorite, err := strconv.ParseBool(key[0])
	if err != nil {
		return nil, 0, pagination.ErrInvalidCursor
	}
	nanos, err := strconv.ParseInt(key[1], 10, 64)
	if err != nil {
		return nil, 0, pagination.ErrInvalidCursor
	}
	id, err := identity.ParseSession(key[2])
	if err != nil {
		return nil, 0, pagination.ErrInvalidCursor
	}
	through, err := strconv.ParseInt(key[3], 10, 64)
	if err != nil || through <= 0 {
		return nil, 0, pagination.ErrInvalidCursor
	}
	return &CatalogAnchor{favorite, time.Unix(0, nanos).UTC(), id}, through, nil
}

func (c *Coordinator) ListPage(
	ctx context.Context,
	filter CatalogFilter,
	cursor string,
	size int,
	control func(runs.ActiveRoot) runs.ControlState,
) (pagination.Page[Card], error) {
	filters := filter.cursorIdentity()
	key, err := pagination.Decode(cursor, catalogNamespace, filters)
	if err != nil {
		return pagination.Page[Card]{}, err
	}
	after, through, err := c.catalogPosition(ctx, key)
	if err != nil {
		return pagination.Page[Card]{}, err
	}
	read := CatalogRead{CatalogFilter: filter, Through: through, After: after, Limit: size + 1}
	cards := make([]Card, 0, read.Limit)
scan:
	for {
		rows, err := c.sessions.ListPage(ctx, read)
		if err != nil {
			return pagination.Page[Card]{}, err
		}
		// A stop or recovery can change which cards match after the SQL read.
		// Keep scanning until the visible page has a successor or the catalog ends.
		for _, entry := range rows {
			card := entry.Card(control)
			if filter.Activity != "" && card.Activity != filter.Activity {
				continue
			}
			cards = append(cards, card)
			if len(cards) == read.Limit {
				break scan
			}
		}
		if len(rows) < read.Limit {
			break
		}
		read.After = rows[len(rows)-1].anchor()
	}
	return pagination.PageOf(cards, size, catalogNamespace, filters, func(card Card) []string {
		return card.anchor().key(through)
	})
}
