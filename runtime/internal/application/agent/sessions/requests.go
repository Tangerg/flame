package sessions

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type RequestFilter struct {
	Through   int64
	SessionID identity.SessionID
	HistoryID string
	RootRunID identity.RunID
	ItemID    identity.ItemID
	Kind      string
}

type RequestPosition struct {
	RootRunID identity.RunID
	ItemID    identity.ItemID
	CreatedAt time.Time
}

// A request page needs the owning Run and continuation, without its history or usage.
type RequestSource struct {
	Root        run.Run
	HistoryID   string
	WorkspaceID string
	Pending     *runs.Pending
}

type RequestSet struct {
	Root        RunState
	WorkspaceID string
	Requests    []runs.OpenRequest
}

type RequestRow struct {
	Set     *RequestSet
	Request runs.OpenRequest
}

func (c *QueryCoordinator) OpenRequests(ctx context.Context, sessionID identity.SessionID, historyID string, rootID identity.RunID) (RequestSet, error) {
	var set RequestSet
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		sources, err := c.interrupts.RequestSources(ctx, []identity.RunID{rootID})
		if err != nil {
			return err
		}
		if len(sources) == 0 {
			return runs.ErrNotFound
		}
		source := sources[0]
		if err := checkRunSession(source.Root, source.HistoryID, sessionID, historyID); err != nil {
			return err
		}
		if source.Root.Lineage().IsChild() {
			return transcript.ErrNotRoot
		}
		if source.Root.State().IsTerminal() {
			return runs.ErrFinished
		}
		sets, err := c.requestSets(ctx, sources)
		if err != nil {
			return err
		}
		set = *sets[rootID]
		return nil
	})
	return set, err
}

func (c *QueryCoordinator) requestSets(ctx context.Context, sources []RequestSource) (map[identity.RunID]*RequestSet, error) {
	var ids []identity.ItemID
	for _, s := range sources {
		if s.Pending != nil {
			ids = s.Pending.AppendRequestItemIDs(ids)
		}
	}
	items, err := c.transcript.ItemsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	sets := make(map[identity.RunID]*RequestSet, len(sources))
	for _, s := range sources {
		set := &RequestSet{Root: RunState{Run: s.Root, HistoryID: s.HistoryID}, WorkspaceID: s.WorkspaceID}
		if pending := s.Pending; pending != nil {
			if s.Root.State() != run.Waiting || s.Root.Lineage().IsChild() {
				return nil, fmt.Errorf("sessions: run %q cannot own requests", s.Root.ID())
			}
			requests, err := pending.OpenRequests(s.Root.SessionID(), items)
			if err != nil {
				return nil, fmt.Errorf("sessions: requests of run %q: %w", s.Root.ID(), err)
			}
			set.Requests = requests
			set.Root.RequiredCount = len(requests)
			set.Root.RequestVersion = pending.Version
		}
		sets[s.Root.ID()] = set
	}
	return sets, nil
}

// Page by individual prompts, reading each owning set and its condition in
// the same database snapshot. The continuation itself remains private.
func (c *QueryCoordinator) Requests(ctx context.Context, filter RequestFilter, cursor string, size int) (pagination.Page[RequestRow], error) {
	var result pagination.Page[RequestRow]
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		if !filter.SessionID.IsZero() {
			history, err := c.sessions.HistoryID(ctx, filter.SessionID)
			if err != nil {
				return err
			}
			if filter.HistoryID != "" && history != filter.HistoryID {
				return ErrHistoryChanged
			}
			filter.HistoryID = history
		}
		if err := c.requireRoot(ctx, filter.RootRunID); err != nil {
			return err
		}
		scope := []string{filter.SessionID.String(), filter.HistoryID, filter.RootRunID.String(), filter.Kind, filter.ItemID.String()}
		anchor, err := pagination.Decode(cursor, requestPageNamespace, scope)
		if err != nil {
			return err
		}
		var after *RequestPosition
		if len(anchor) > 0 {
			if len(anchor) != 3 {
				return pagination.ErrInvalidCursor
			}
			nanos, err := strconv.ParseInt(anchor[0], 10, 64)
			if err != nil {
				return pagination.ErrInvalidCursor
			}
			itemID, err := identity.ParseItem(anchor[1])
			if err != nil {
				return pagination.ErrInvalidCursor
			}
			filter.Through, err = strconv.ParseInt(anchor[2], 10, 64)
			if err != nil || filter.Through <= 0 {
				return pagination.ErrInvalidCursor
			}
			after = &RequestPosition{CreatedAt: time.Unix(0, nanos), ItemID: itemID}
		}
		positions, err := c.interrupts.RequestIndex(ctx, filter, after, size+1)
		if err != nil {
			return err
		}
		if filter.Through == 0 && len(positions) > size {
			filter.Through, err = c.transcript.LastOrdinal(ctx, filter.SessionID)
			if err != nil {
				return err
			}
		}
		page, err := pagination.PageOf(positions, size, requestPageNamespace, scope, func(value RequestPosition) []string {
			return []string{strconv.FormatInt(value.CreatedAt.UnixNano(), 10), value.ItemID.String(), strconv.FormatInt(filter.Through, 10)}
		})
		if err != nil {
			return err
		}
		result.NextCursor = page.NextCursor
		if len(page.Rows) == 0 {
			return nil
		}
		ids := make([]identity.RunID, len(page.Rows))
		for i, item := range page.Rows {
			ids[i] = item.RootRunID
		}
		sources, err := c.interrupts.RequestSources(ctx, ids)
		if err != nil {
			return err
		}
		loaded, err := c.requestSets(ctx, sources)
		if err != nil {
			return err
		}
		result.Rows = make([]RequestRow, 0, len(page.Rows))
		for _, position := range page.Rows {
			set := loaded[position.RootRunID]
			if set == nil {
				return fmt.Errorf("sessions: missing request root %q", position.RootRunID)
			}
			request, ok := set.ByItem(position.ItemID)
			if !ok {
				return fmt.Errorf("sessions: indexed request %q is missing", position.ItemID)
			}
			result.Rows = append(result.Rows, RequestRow{Set: set, Request: request})
		}
		return nil
	})
	return result, err
}

func (s RequestSet) ByItem(id identity.ItemID) (runs.OpenRequest, bool) {
	for _, request := range s.Requests {
		if request.Item.ID() == id {
			return request, true
		}
	}
	return runs.OpenRequest{}, false
}
