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

// An itemWindow presents items until its bytes are used up.
type itemWindow struct {
	handler   *Handler
	limit     int
	remaining int
	items     []protocol.Item
}

func (s *Handler) itemWindow(count, bytes *int) (itemWindow, error) {
	limit, err := pagination.PageSize(count)
	if err != nil {
		return itemWindow{}, wirePageError(err)
	}
	remaining := maxInlineWindowBytes
	if bytes != nil {
		if *bytes <= 0 {
			return itemWindow{}, protocol.ErrInvalidParams
		}
		remaining = min(remaining, *bytes)
	}
	return itemWindow{handler: s, limit: limit, remaining: remaining}, nil
}

// Even a one-byte window must advance, so its first item always gets in.
func (w *itemWindow) consume(ctx context.Context) sessions.ItemConsumer {
	return func(row sessions.ItemRecord) (bool, error) {
		item, size, err := w.present(ctx, row)
		if err != nil || size > w.remaining && len(w.items) > 0 {
			return false, err
		}
		if w.items == nil {
			w.items = make([]protocol.Item, 0, w.limit)
		}
		return true, w.place(ctx, item, size)
	}
}

func (w *itemWindow) add(ctx context.Context, row sessions.ItemRecord) error {
	item, size, err := w.present(ctx, row)
	if err != nil {
		return err
	}
	return w.place(ctx, item, size)
}

func (w *itemWindow) present(ctx context.Context, row sessions.ItemRecord) (protocol.Item, int, error) {
	item, err := w.handler.items().publicItem(ctx, row)
	if err != nil {
		return protocol.Item{}, 0, err
	}
	encoded, err := json.Marshal(item)
	return item, len(encoded), err
}

// A body that exceeds the budget travels as a reference to its content.
func (w *itemWindow) place(ctx context.Context, item protocol.Item, size int) error {
	if size > w.remaining {
		data, err := json.Marshal(item.Body, json.Deterministic(true))
		if err != nil {
			return err
		}
		ref, err := w.handler.itemReference(ctx, item.SessionKey, item.ID, completeBodyPart, data, "application/json", "")
		if err != nil {
			return err
		}
		item.Body = protocol.ItemBody{Type: protocol.BodyDeferred, Content: ref}
		encoded, err := json.Marshal(item)
		if err != nil {
			return err
		}
		size = len(encoded)
	}
	w.items = append(w.items, item)
	w.remaining -= size
	return nil
}

func (s *Handler) presentHistory(ctx context.Context, key protocol.SessionKey, items []protocol.Item, page sessions.HistoryPage) (*protocol.ItemPage, error) {
	inputs := make([]protocol.InputRecord, len(page.Inputs))
	for i, input := range page.Inputs {
		record, err := s.presentInput(ctx, key, input)
		if err != nil {
			return nil, err
		}
		inputs[i] = *record
	}
	return &protocol.ItemPage{Page: *protocol.NewPageWithCursor(items, s.pageCursor(ctx, page.NextItems)), Runs: s.presentRuns(ctx, page.Runs), Inputs: inputs}, nil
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
	window, err := s.itemWindow(new(1), nil)
	if err != nil {
		return nil, err
	}
	if err := window.add(ctx, row); err != nil {
		return nil, err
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

func (s *Handler) ListItems(ctx context.Context, in protocol.ListItemsRequest) (*protocol.ItemPage, error) {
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
	window, err := s.itemWindow(in.Limit, in.ItemBytes)
	if err != nil {
		return nil, err
	}
	page, err := s.queries.History(ctx, f, position, window.limit, window.consume(ctx))
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	return s.presentHistory(ctx, in.SessionKey, window.items, page)
}

func (s *Handler) ListItemResults(ctx context.Context, in protocol.ListResultsRequest) (*protocol.Page[protocol.ResultRecord], error) {
	f, err := s.itemFilter(ctx, protocol.SessionKey{SessionID: in.SessionID, HistoryID: in.HistoryID}, in.RunID, in.IncludeChildren, in.Order)
	if err != nil {
		return nil, err
	}
	if f.ResultsOf, err = identifyTool(in.Tool); err != nil {
		return nil, err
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
