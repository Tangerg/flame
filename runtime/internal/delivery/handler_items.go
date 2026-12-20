package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const maxInlineWindowBytes = 1 << 20

type itemWindow struct {
	limit   int
	items   []protocol.Item
	consume sessions.ItemConsumer
}

func (s *Handler) itemWindow(ctx context.Context, count, bytes *int) (*itemWindow, error) {
	limit, err := pagination.PageSize(count)
	if err != nil {
		return nil, wirePageError(err)
	}
	remaining := maxInlineWindowBytes
	if bytes != nil {
		if *bytes <= 0 {
			return nil, protocol.ErrInvalidParams
		}
		remaining = min(remaining, *bytes)
	}
	source, err := s.feedbackProvider(ctx)
	if err != nil {
		return nil, err
	}
	window := &itemWindow{limit: limit, items: make([]protocol.Item, 0, limit)}
	window.consume = func(row sessions.ItemRecord) (bool, error) {
		item, err := s.items().publicItem(ctx, row)
		if err != nil {
			return false, err
		}
		if err := offerFeedback(&item, source); err != nil {
			return false, err
		}
		encoded, err := json.Marshal(item)
		if err != nil {
			return false, err
		}
		if len(encoded) > remaining && len(window.items) == 0 {
			data, err := json.Marshal(item.Body, json.Deterministic(true))
			if err != nil {
				return false, err
			}
			ref, err := s.itemReference(ctx, item.SessionKey, item.ID, completeBodyPart, data, "application/json", "")
			if err != nil {
				return false, err
			}
			item.Body = protocol.ItemBody{Type: protocol.BodyDeferred, Reason: "window_bytes", Content: ref}
			encoded, err = json.Marshal(item)
			if err != nil {
				return false, err
			}
		}
		// Even a one-byte window must advance. Its first item can exceed
		// the requested budget only by the cost of a deferred envelope.
		if len(encoded) > remaining && len(window.items) > 0 {
			return false, nil
		}
		window.items = append(window.items, item)
		remaining -= len(encoded)
		return true, nil
	}
	return window, nil
}

func (w *itemWindow) page(cursor string) *protocol.Page[protocol.Item] {
	return protocol.NewPageWithCursor(w.items, cursor)
}

func wirePageError(err error) error {
	if errors.Is(err, pagination.ErrInvalidCursor) {
		return protocol.ErrCursorInvalid
	}
	if errors.Is(err, pagination.ErrInvalidCursorMaterial) ||
		errors.Is(err, pagination.ErrCursorTooLarge) ||
		errors.Is(err, pagination.ErrInvalidLimit) ||
		errors.Is(err, sessions.ErrItemExceedsWindow) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return err
}

func (s *Handler) readItem(ctx context.Context, in protocol.GetItemRequest) (sessions.ItemRecord, error) {
	var zero sessions.ItemRecord
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return zero, err
	}
	itemID, err := wireIdentity("itemId", in.ItemID, identity.ParseItem)
	if err != nil {
		return zero, err
	}
	row, found, err := s.queries.Item(ctx, id, in.HistoryID, itemID)
	if errors.Is(err, sessions.ErrItemNotCommitted) {
		return zero, protocol.ErrItemNotCommitted
	}
	if err != nil {
		return zero, wireHistoryError(err)
	}
	if !found {
		return zero, protocol.ErrNotFound
	}
	return row, nil
}

func (s *Handler) GetItem(ctx context.Context, in protocol.GetItemRequest) (*protocol.Item, error) {
	row, err := s.readItem(ctx, in)
	if err != nil {
		return nil, err
	}
	window, err := s.itemWindow(ctx, new(1), nil)
	if err != nil {
		return nil, err
	}
	ok, err := window.consume(row)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, wirePageError(sessions.ErrItemExceedsWindow)
	}
	return &window.items[0], nil
}

func (s *Handler) GetItemResult(ctx context.Context, in protocol.GetItemRequest) (*protocol.ResultRecord, error) {
	row, err := s.readItem(ctx, in)
	if errors.Is(err, protocol.ErrItemNotCommitted) {
		return nil, protocol.ErrResultUnavailable
	}
	if err != nil {
		return nil, err
	}
	record, err := s.resultRecord(ctx, row)
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (s *Handler) itemFilter(ctx context.Context, key protocol.SessionKey, runID string, children *bool, order protocol.ItemOrder) (sessions.ItemFilter, error) {
	var f sessions.ItemFilter
	var err error
	if key.SessionID == "" && (runID != "" || key.HistoryID != "") {
		return f, protocol.ErrInvalidParams
	}
	f.SessionID, err = optionalSessionParameter(key.SessionID)
	if err != nil {
		return f, err
	}
	f.HistoryID = key.HistoryID
	f.RunID, err = wireIdentity("runId", runID, identity.ParseOptionalRun)
	if err != nil {
		return f, err
	}
	f.IncludeChildren = includeChildren(children)
	f.Order, err = sequenceOrderFromWire(order)
	return f, err
}

func (s *Handler) ListItems(ctx context.Context, in protocol.ListItemsRequest) (*protocol.Page[protocol.Item], error) {
	if in.SessionID == "" || in.HistoryID == "" {
		return nil, protocol.ErrInvalidParams
	}
	f, err := s.itemFilter(ctx, in.SessionKey, in.RunID, in.IncludeChildren, in.Order)
	if err != nil {
		return nil, err
	}
	for _, kind := range in.Kind {
		f.Kinds = append(f.Kinds, string(kind))
	}
	position, err := s.pagePosition(ctx, in.Cursor)
	if err != nil {
		return nil, err
	}
	window, err := s.itemWindow(ctx, in.Limit, in.ItemBytes)
	if err != nil {
		return nil, err
	}
	next, err := s.queries.Items(ctx, f, position, window.limit, window.consume)
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	return window.page(s.pageCursor(ctx, next)), nil
}

func (s *Handler) ListItemResults(ctx context.Context, in protocol.ListResultsRequest) (*protocol.Page[protocol.ResultRecord], error) {
	f, err := s.itemFilter(ctx, protocol.SessionKey{SessionID: in.SessionID, HistoryID: in.HistoryID}, in.RunID, in.IncludeChildren, in.Order)
	if err != nil {
		return nil, err
	}
	ref, authority, err := identifyTool(in.Tool)
	if err != nil {
		return nil, err
	}
	f.ResultSource = ref
	if !authority.IsZero() {
		f.Authority = authority.String()
	}
	limit, position, err := s.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	results := make([]protocol.ResultRecord, 0, limit)
	next, err := s.queries.Items(ctx, f, position, limit, func(row sessions.ItemRecord) (bool, error) {
		record, err := s.resultRecord(ctx, row)
		if err != nil {
			return false, err
		}
		results = append(results, record)
		return true, nil
	})
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	return protocol.NewPageWithCursor(results, s.pageCursor(ctx, next)), nil
}

func sequenceOrderFromWire(order protocol.ItemOrder) (transcript.SequenceOrder, error) {
	switch order {
	case protocol.ItemOrderAsc:
		return transcript.OldestFirst, nil
	case "", protocol.ItemOrderDesc:
		return transcript.NewestFirst, nil
	default:
		return "", protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("unknown order %q", order))
	}
}

func wireItemScopeError(err error) error {
	if errors.Is(err, session.ErrNotFound) {
		return protocol.ErrNotFound
	}
	return wireRunAccessError(wireHistoryError(err))
}
