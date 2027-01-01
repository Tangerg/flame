package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const maxInlineWindowBytes = 1 << 20

// A page needs the encoded length without retaining another copy of the body.
type itemBytes int

func (n *itemBytes) Write(p []byte) (int, error) {
	*n += itemBytes(len(p))
	return len(p), nil
}

func itemSize(item protocol.Item) (int, error) {
	var n itemBytes
	err := json.MarshalWrite(&n, item)
	return int(n), err
}

// An itemWindow presents items until its bytes are used up.
type itemWindow struct {
	handler   *handler
	limit     int
	remaining int
	items     []protocol.Item
}

func (h *handler) itemWindow(count, bytes *int) (itemWindow, error) {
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
	return itemWindow{handler: h, limit: limit, remaining: remaining}, nil
}

// Even a one-byte window must advance, so its first item always gets in.
func (w *itemWindow) consume(ctx context.Context) sessions.ItemConsumer {
	return func(row sessions.ItemRecord) (sessions.ItemStep, error) {
		item, size, err := w.present(ctx, row)
		if err != nil || size > w.remaining && len(w.items) > 0 {
			return sessions.LeaveItem, err
		}
		if err := w.place(ctx, item, size); err != nil {
			return sessions.LeaveItem, err
		}
		if w.remaining <= 0 {
			return sessions.TakeLastItem, nil
		}
		return sessions.TakeItem, nil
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
	size, err := itemSize(item)
	return item, size, err
}

// A body that exceeds the budget travels as a reference to its content.
func (w *itemWindow) place(ctx context.Context, item protocol.Item, size int) error {
	if size > w.remaining {
		data, err := json.Marshal(item.Body, json.Deterministic(true))
		if err != nil {
			return err
		}
		ref, err := w.handler.itemReference(ctx, itemSource{SessionKey: item.SessionKey, ItemID: item.ID, Field: completeBody}, protocol.Content{Purpose: protocol.ContentResult, MediaType: "application/json"}, data)
		if err != nil {
			return err
		}
		item.Body = protocol.ItemBody{Type: protocol.BodyDeferred, Content: ref}
		size, err = itemSize(item)
		if err != nil {
			return err
		}
	}
	w.items = append(w.items, item)
	w.remaining -= size
	return nil
}

func (h *handler) presentHistory(ctx context.Context, key protocol.SessionKey, items []protocol.Item, page sessions.HistoryPage, controls runControls) (*protocol.ItemPage, error) {
	inputs := make([]protocol.InputRecord, len(page.Inputs))
	for i, input := range page.Inputs {
		record, err := h.presentInput(ctx, key, input)
		if err != nil {
			return nil, err
		}
		inputs[i] = *record
	}
	return &protocol.ItemPage{Page: *protocol.NewPageWithCursor(items, h.pageCursor(ctx, page.NextItems)), Runs: h.presentRuns(ctx, page.Runs, controls), Inputs: inputs}, nil
}

func wirePageError(err error) error {
	if errors.Is(err, pagination.ErrInvalidCursor) {
		return protocol.ErrCursorInvalid
	}
	if errors.Is(err, pagination.ErrInvalidCursorMaterial) ||
		errors.Is(err, pagination.ErrCursorTooLarge) ||
		errors.Is(err, pagination.ErrInvalidLimit) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return err
}

func (h *handler) readItem(ctx context.Context, in protocol.GetItemRequest) (sessions.ItemRecord, error) {
	var zero sessions.ItemRecord
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return zero, err
	}
	itemID, err := wireIdentity("itemId", in.ItemID, identity.ParseItem)
	if err != nil {
		return zero, err
	}
	row, found, err := h.Queries.Item(ctx, id, in.HistoryID, itemID)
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

func (h *handler) GetItem(ctx context.Context, in protocol.GetItemRequest) (*protocol.Item, error) {
	row, err := h.readItem(ctx, in)
	if err != nil {
		return nil, err
	}
	window, err := h.itemWindow(new(1), nil)
	if err != nil {
		return nil, err
	}
	if err := window.add(ctx, row); err != nil {
		return nil, err
	}
	return &window.items[0], nil
}

func (h *handler) GetItemResult(ctx context.Context, in protocol.GetItemRequest) (*protocol.ResultRecord, error) {
	row, err := h.readItem(ctx, in)
	if errors.Is(err, protocol.ErrItemNotCommitted) {
		return nil, protocol.ErrResultUnavailable
	}
	if err != nil {
		return nil, err
	}
	record, err := h.resultRecord(ctx, row)
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func itemFilter(key protocol.SessionKey, runID string, children *bool, order protocol.ItemOrder) (sessions.ItemFilter, error) {
	var f sessions.ItemFilter
	var err error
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

func (h *handler) ListItems(ctx context.Context, in protocol.ListItemsRequest) (*protocol.ItemPage, error) {
	f, err := itemFilter(in.SessionKey, in.RunID, in.IncludeChildren, in.Order)
	if err != nil {
		return nil, err
	}
	if in.AfterOrdinal != "" {
		f.Beyond, err = strconv.ParseInt(in.AfterOrdinal, 10, 64)
		if err != nil {
			return nil, protocol.ErrInvalidParams
		}
	}
	for _, kind := range in.Kind {
		f.Kinds = append(f.Kinds, string(kind))
	}
	position, err := h.pagePosition(ctx, in.Cursor)
	if err != nil {
		return nil, err
	}
	window, err := h.itemWindow(in.Limit, in.ItemBytes)
	if err != nil {
		return nil, err
	}
	page, err := h.Queries.History(ctx, f, position, window.limit, window.consume(ctx))
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	return h.presentHistory(ctx, in.SessionKey, window.items, page, h.runControls(page.Runs))
}

func (h *handler) GetResultOrigins(ctx context.Context, in protocol.ResultOriginsRequest) (*protocol.ResultOrigins, error) {
	origins, err := h.Queries.ResultOrigins(ctx, in.InvocationIDs, includeChildren(in.IncludeChildren))
	if err != nil {
		return nil, err
	}
	out := make(map[string]protocol.ResultOrigin, len(origins))
	for _, origin := range origins {
		out[origin.InvocationID] = protocol.ResultOrigin{
			SessionKey: protocol.SessionKey{SessionID: origin.SessionID.String(), HistoryID: origin.HistoryID},
			ItemID:     origin.ItemID.String(), Tool: presentToolID(origin.Tool),
		}
	}
	return &protocol.ResultOrigins{Origins: out}, nil
}

func (h *handler) ListItemResults(ctx context.Context, in protocol.ListResultsRequest) (*protocol.Page[protocol.ResultRecord], error) {
	f, err := itemFilter(protocol.SessionKey{SessionID: in.SessionID, HistoryID: in.HistoryID}, in.RunID, in.IncludeChildren, in.Order)
	if err != nil {
		return nil, err
	}
	if f.ResultsOf, err = identifyTool(in.Tool); err != nil {
		return nil, err
	}
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	results := make([]protocol.ResultRecord, 0, limit)
	next, err := h.Queries.Items(ctx, f, position, limit, func(row sessions.ItemRecord) (sessions.ItemStep, error) {
		record, err := h.resultRecord(ctx, row)
		if err != nil {
			return sessions.LeaveItem, err
		}
		results = append(results, record)
		return sessions.TakeItem, nil
	})
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	return protocol.NewPageWithCursor(results, h.pageCursor(ctx, next)), nil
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
	if errors.Is(err, transcript.ErrNotRoot) {
		return protocol.ErrInvalidParams
	}
	if errors.Is(err, session.ErrNotFound) {
		return protocol.ErrNotFound
	}
	return wireRunAccessError(wireHistoryError(err))
}
