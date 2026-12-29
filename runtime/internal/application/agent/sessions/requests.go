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

type Request struct {
	Item     transcript.Item
	Approval *runs.ApprovalPrompt
}

type RequestSet struct {
	Root        RunRecord
	WorkspaceID string
	Requests    []Request
}

type RequestRow struct {
	Set     *RequestSet
	Request Request
}

func (c *QueryCoordinator) OpenRequests(ctx context.Context, sessionID identity.SessionID, historyID string, rootID identity.RunID) (RequestSet, error) {
	var set RequestSet
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		root, err := c.RunDetail(ctx, rootID, sessionID, historyID)
		if err != nil {
			return err
		}
		if root.Lineage().IsChild() {
			return transcript.ErrNotRoot
		}
		if root.State().IsTerminal() {
			return runs.ErrRunFinished
		}
		set, err = c.requestSet(ctx, root.RunRecord)
		return err
	})
	return set, err
}

func (c *QueryCoordinator) requestSet(ctx context.Context, root RunRecord) (RequestSet, error) {
	session, err := c.sessions.Get(ctx, root.SessionID())
	if err != nil {
		return RequestSet{}, err
	}
	set := RequestSet{Root: root, WorkspaceID: session.Workspace().ID()}
	if root.State() != run.Waiting {
		return set, nil
	}
	pending, found, err := c.interrupts.Get(ctx, root.ID())
	if err != nil {
		return RequestSet{}, err
	}
	if !found || len(pending.Interrupts) != root.RequiredCount {
		return RequestSet{}, fmt.Errorf("sessions: waiting run %q lacks a complete request set", root.ID())
	}
	items := make(map[identity.ItemID]transcript.Item, len(pending.Interrupts))
	for _, open := range pending.Interrupts {
		item, found, err := c.transcript.Item(ctx, open.ItemID)
		if err != nil {
			return RequestSet{}, err
		}
		if !found || item.SessionID() != root.SessionID() {
			return RequestSet{}, fmt.Errorf("sessions: missing request item %q", open.ItemID)
		}
		items[open.ItemID] = item
	}
	if _, err := pending.ProjectInterrupts(items); err != nil {
		return RequestSet{}, fmt.Errorf("sessions: requests of run %q: %w", root.ID(), err)
	}
	for _, open := range pending.Interrupts {
		request := Request{Item: items[open.ItemID]}
		if open.Approval != nil {
			prompt, err := open.Approval.Prompt(request.Item)
			if err != nil {
				return RequestSet{}, err
			}
			request.Approval = &prompt
		}
		set.Requests = append(set.Requests, request)
	}
	return set, nil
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
		loaded := make(map[identity.RunID]*RequestSet)
		for _, position := range page.Rows {
			set := loaded[position.RootRunID]
			if set == nil {
				root, err := c.runs.RunDetail(ctx, position.RootRunID)
				if err != nil {
					return err
				}
				batch, err := c.requestSet(ctx, root.RunRecord)
				if err != nil {
					return err
				}
				set = &batch
				loaded[position.RootRunID] = set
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

func (s RequestSet) ByItem(id identity.ItemID) (Request, bool) {
	for _, request := range s.Requests {
		if request.Item.ID() == id {
			return request, true
		}
	}
	return Request{}, false
}
