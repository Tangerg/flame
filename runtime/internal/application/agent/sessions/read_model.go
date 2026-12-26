package sessions

import (
	"context"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type RunOverview struct {
	Activity       session.Activity
	LastActivityAt time.Time
	ActiveRoot     *run.Run
	OpenRequests   int
	LastRoot       *run.Run
	HasFailedChild bool
}

func (o RunOverview) CurrentActivity(control runs.ControlState) session.Activity {
	if control.Stopping {
		return session.ActivityStopping
	}
	if control.Recovering {
		return session.ActivityRecovering
	}
	return o.Activity
}

type Preferences struct {
	Version  string
	Favorite bool
}

type CatalogEntry struct {
	Preferences Preferences
	HistoryID   string
	Session     session.Session
	RunOverview
}

func (e CatalogEntry) Version() string {
	return e.HistoryID + "." + strconv.FormatUint(e.Session.Revision(), 10)
}

const viewPageNamespace = "sessions"

const catalogAnchorFields = 4

func catalogAnchorKey(entry CatalogEntry, through int64) []string {
	value := entry.Session
	key := [catalogAnchorFields]string{strconv.FormatBool(entry.Preferences.Favorite), strconv.FormatInt(entry.LastActivityAt.UnixNano(), 10), value.ID().String(), strconv.FormatInt(through, 10)}
	return key[:]
}

func parseCatalogAnchor(key []string) (*session.CatalogAnchor, error) {
	if len(key) == 0 {
		return nil, nil
	}
	if len(key) != catalogAnchorFields {
		return nil, pagination.ErrInvalidCursor
	}
	favorite, err := strconv.ParseBool(key[0])
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	activityNanos, err := strconv.ParseInt(key[1], 10, 64)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	sessionID, err := identity.ParseSession(key[2])
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	anchor, err := session.NewCatalogAnchor(favorite, time.Unix(0, activityNanos).UTC(), sessionID)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	return &anchor, nil
}

func (c *Coordinator) ListPage(
	ctx context.Context,
	filter session.CatalogFilter,
	cursor string,
	size int,
	control func(run.Run) runs.ControlState,
) (pagination.Page[CatalogEntry], error) {
	if err := filter.Validate(); err != nil {
		return pagination.Page[CatalogEntry]{}, err
	}
	filterIdentity := filter.CursorIdentity()
	encodedAnchor, err := pagination.Decode(cursor, viewPageNamespace, filterIdentity)
	if err != nil {
		return pagination.Page[CatalogEntry]{}, err
	}
	after, err := parseCatalogAnchor(encodedAnchor)
	if err != nil {
		return pagination.Page[CatalogEntry]{}, err
	}
	var through int64
	if after == nil {
		through, err = c.sessions.CatalogVersion(ctx)
		if err != nil {
			return pagination.Page[CatalogEntry]{}, err
		}
	} else {
		through, err = strconv.ParseInt(encodedAnchor[3], 10, 64)
		if err != nil || through <= 0 {
			return pagination.Page[CatalogEntry]{}, pagination.ErrInvalidCursor
		}
	}
	// A running tree can have an in-process stop or recovery barrier. Filter
	// those candidates before taking the page, even if they occupy a full read.
	values := make([]CatalogEntry, 0, size+1)
	for len(values) <= size {
		read, err := session.NewCatalogRead(filter, after, size+1)
		if err != nil {
			return pagination.Page[CatalogEntry]{}, err
		}
		rows, err := c.sessions.ListPage(ctx, read, through)
		if err != nil {
			return pagination.Page[CatalogEntry]{}, err
		}
		for _, entry := range rows {
			if root := entry.ActiveRoot; root != nil {
				entry.Activity = entry.CurrentActivity(control(*root))
			}
			if desired := filter.Activity(); desired == "" || entry.Activity == desired {
				values = append(values, entry)
			}
		}
		if len(rows) <= size || len(values) > size {
			break
		}
		last := rows[len(rows)-1]
		anchor, err := session.NewCatalogAnchor(last.Preferences.Favorite, last.LastActivityAt, last.Session.ID())
		if err != nil {
			return pagination.Page[CatalogEntry]{}, err
		}
		after = &anchor
	}
	return pagination.PageOf(values, size, viewPageNamespace, filterIdentity, func(e CatalogEntry) []string { return catalogAnchorKey(e, through) })
}

func (c *Coordinator) Info(ctx context.Context, id identity.SessionID) (Info, error) {
	return c.material.ReadInfo(ctx, id)
}
