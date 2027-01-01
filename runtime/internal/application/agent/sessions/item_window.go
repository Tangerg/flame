package sessions

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

var ErrItemNotCommitted = errors.New("sessions: input has not committed a transcript item")

// ItemRevisions selects records newer than the revision read for each ID.
// Revisions start at one, so zero selects an item the reader hasn't seen.
type ItemRevisions map[identity.ItemID]int64

type ItemFilter struct {
	// Beyond and Through bound the ordinals. Zero does not.
	Beyond          int64
	Through         int64
	SessionID       identity.SessionID
	HistoryID       string
	RunID           identity.RunID
	ItemID          identity.ItemID
	IncludeChildren bool
	Kinds           []string
	Order           transcript.SequenceOrder
	AfterRevision   ItemRevisions
	// Active selects running items and inputs still awaiting a response.
	Active bool
	// ResultsOf selects the results of one exact Tool.
	ResultsOf tool.Identity
}

const UnlimitedItems = -1

type ItemPosition struct {
	Ordinal    int64
	FinishedAt int64
	ItemID     identity.ItemID
}

type ResultOrigin struct {
	InvocationID string
	SessionID    identity.SessionID
	HistoryID    string
	ItemID       identity.ItemID
	Tool         tool.Identity
}

func (c *QueryCoordinator) ResultOrigins(ctx context.Context, ids []string, includeChildren bool) ([]ResultOrigin, error) {
	var origins []ResultOrigin
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		var err error
		origins, err = c.transcript.ResultOrigins(ctx, ids, includeChildren)
		return err
	})
	return origins, err
}

type ItemRecord struct {
	transcript.Item
	HistoryID string
	Position  ItemPosition
	Revision  int64
	Delivery  *InputRecord
	Children  []identity.RunID
}

// Final reports that nothing changes the record any more.
func (r ItemRecord) Final() bool {
	if r.Kind() == transcript.UserMessage {
		return !r.Delivery.AwaitingResponse()
	}
	return r.Status() != transcript.ItemRunning && !r.AwaitingAcknowledgement()
}

// An ItemConsumer takes at least the first item. When it fills the page
// exactly, the reader only needs to check whether another row exists.
type ItemConsumer func(ItemRecord) (ItemStep, error)

type ItemStep uint8

const (
	TakeItem ItemStep = iota
	TakeLastItem
	LeaveItem
)

// HistoryPage is what belongs to the items of a page: the complete trees of
// their Runs, oldest first, and the messages that these Runs accepted and that
// are not in the history.
type HistoryPage struct {
	NextItems string
	Runs      []RunRecord
	Inputs    []InputRecord
}

func (c *QueryCoordinator) Item(ctx context.Context, id identity.SessionID, history string, itemID identity.ItemID) (ItemRecord, bool, error) {
	var item ItemRecord
	var found bool
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		if history == "" {
			return ErrHistoryChanged
		}
		filter := ItemFilter{
			SessionID: id, HistoryID: history, ItemID: itemID,
			IncludeChildren: true, Order: transcript.NewestFirst,
		}
		_, err := c.transcript.WalkItems(ctx, filter, ItemPosition{}, 1, func(row ItemRecord) (ItemStep, error) {
			item, found = row, true
			return TakeItem, nil
		})
		if err != nil || found {
			return err
		}
		// A hit already matched the history in the query. Distinguish a
		// replaced history from an input awaiting publication on a miss.
		if err := c.sessions.CheckHistory(ctx, id, history); err != nil {
			return err
		}
		admitted, err := c.transcript.HasInput(ctx, id, itemID)
		if err != nil {
			return err
		}
		if admitted {
			return ErrItemNotCommitted
		}
		return nil
	})
	return item, found, err
}

func (c *QueryCoordinator) History(ctx context.Context, filter ItemFilter, cursor string, limit int, consume ItemConsumer) (HistoryPage, error) {
	var page HistoryPage
	err := c.itemScope(ctx, filter, func(ctx context.Context, filter ItemFilter) error {
		var members []identity.RunID
		next, err := c.readItems(ctx, filter, cursor, limit, func(row ItemRecord) (ItemStep, error) {
			step, err := consume(row)
			if step != LeaveItem && err == nil {
				members = append(members, row.RunID())
			}
			return step, err
		})
		if err != nil {
			return err
		}
		page, err = c.around(ctx, filter, members)
		page.NextItems = next.cursor
		return err
	})
	return page, err
}

func (c *QueryCoordinator) around(ctx context.Context, filter ItemFilter, members []identity.RunID) (HistoryPage, error) {
	var page HistoryPage
	var err error
	page.Runs, err = c.runs.RunTrees(ctx, members)
	if err != nil {
		return page, err
	}
	var roots []identity.RunID
	// Additional trees for Session controls do not contribute queued inputs.
	for _, record := range page.Runs {
		if record.ID() == filter.RunID || filter.RunID.IsZero() && record.Lineage().IsRoot() {
			roots = append(roots, record.RootID())
		}
	}
	if len(roots) > 0 {
		page.Inputs, err = c.material.UnappliedInputs(ctx, filter.SessionID, roots)
	}
	return page, err
}

func (c *QueryCoordinator) Items(ctx context.Context, filter ItemFilter, cursor string, limit int, consume ItemConsumer) (string, error) {
	var next itemContinuation
	err := c.itemScope(ctx, filter, func(ctx context.Context, filter ItemFilter) error {
		var err error
		next, err = c.readItems(ctx, filter, cursor, limit, consume)
		return err
	})
	return next.cursor, err
}

func (c *QueryCoordinator) itemScope(ctx context.Context, filter ItemFilter, read func(context.Context, ItemFilter) error) error {
	return c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.bindPageHistory(ctx, filter.SessionID, &filter.HistoryID); err != nil {
			return err
		}
		if !filter.RunID.IsZero() {
			if _, err := c.runInSession(ctx, filter.RunID, filter.SessionID); err != nil {
				return err
			}
		}
		return read(ctx, filter)
	})
}

type itemContinuation struct {
	last   ItemPosition
	cursor string
}

func (c *QueryCoordinator) readItems(ctx context.Context, f ItemFilter, cursor string, limit int, consume ItemConsumer) (itemContinuation, error) {
	namespace := "items.list"
	kinds := slices.Clone(f.Kinds)
	slices.Sort(kinds)
	scope := []string{f.SessionID.String(), f.HistoryID, f.RunID.String(), strconv.FormatBool(f.IncludeChildren), f.Order.String(), strings.Join(kinds, ",")}
	if f.Beyond != 0 {
		scope = append(scope, strconv.FormatInt(f.Beyond, 10))
	}
	results := !f.ResultsOf.IsZero()
	if results {
		namespace = "items.results"
		scope = append(scope, f.ResultsOf.Ref.String(), f.ResultsOf.Authority.String())
	}
	key, err := pagination.Decode(cursor, namespace, scope)
	if err != nil {
		return itemContinuation{}, err
	}
	// Descending ordinal reads are already bounded by the previous page.
	bounded := results || f.Order == transcript.OldestFirst
	var after ItemPosition
	if bounded && len(key) > 0 {
		f.Through, err = strconv.ParseInt(key[len(key)-1], 10, 64)
		if err != nil || f.Through <= 0 {
			return itemContinuation{}, pagination.ErrInvalidCursor
		}
		key = key[:len(key)-1]
	}
	if key != nil {
		switch {
		case results && len(key) == 2:
			after.FinishedAt, err = strconv.ParseInt(key[0], 10, 64)
			if err != nil {
				return itemContinuation{}, pagination.ErrInvalidCursor
			}
			after.ItemID, err = identity.ParseItem(key[1])
			if err != nil {
				return itemContinuation{}, pagination.ErrInvalidCursor
			}
		case !results && len(key) == 1:
			after.Ordinal, err = strconv.ParseInt(key[0], 10, 64)
			if err != nil || after.Ordinal <= 0 {
				return itemContinuation{}, pagination.ErrInvalidCursor
			}
		default:
			return itemContinuation{}, pagination.ErrInvalidCursor
		}
	}
	last, err := c.transcript.WalkItems(ctx, f, after, limit, consume)
	if err != nil || last.Ordinal == 0 {
		return itemContinuation{}, err
	}
	key = []string{strconv.FormatInt(last.Ordinal, 10)}
	if results {
		key = []string{strconv.FormatInt(last.FinishedAt, 10), last.ItemID.String()}
	}
	if bounded {
		if f.Through == 0 {
			f.Through, err = c.transcript.LastOrdinal(ctx, f.SessionID)
			if err != nil {
				return itemContinuation{}, err
			}
		}
		key = append(key, strconv.FormatInt(f.Through, 10))
	}
	cursor, err = pagination.Encode(namespace, scope, key)
	return itemContinuation{last: last, cursor: cursor}, err
}
