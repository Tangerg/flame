package sessions

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

var ErrItemNotCommitted = errors.New("sessions: input has not committed a transcript item")
var ErrItemExceedsWindow = errors.New("sessions: the first item cannot fit in this window")

type ItemFilter struct {
	// Beyond and Through bound the ordinals. Zero does not.
	Beyond          int64
	Through         int64
	SessionID       identity.SessionID
	HistoryID       string
	RunID           identity.RunID
	IncludeChildren bool
	Kinds           []string
	Order           transcript.SequenceOrder
	ItemIDs         []identity.ItemID
	// Open selects what unfinished Runs still work on.
	Open bool
	// ResultsOf selects the results of one exact Tool.
	ResultsOf tool.Identity
}

type ItemPosition struct {
	Ordinal   int64
	SettledAt int64
	ItemID    identity.ItemID
}

type ItemRecord struct {
	transcript.Item
	HistoryID     string
	Position      ItemPosition
	Revision      int64
	Delivery      *InputRecord
	Children      []identity.RunID
	ThroughItemID identity.ItemID
}

// Final reports that nothing changes the record any more.
func (r ItemRecord) Final() bool {
	switch body := r.Body().(type) {
	case transcript.UserMessageBody:
		return r.Delivery.ResponseRecorded || !r.Delivery.RootFinishedAt.IsZero()
	case transcript.QuestionBody:
		return r.Decision().By != ""
	case transcript.ToolCallBody:
		return r.Status() != transcript.ItemRunning && !(body.OutcomeUnknown() && body.AcknowledgedAt.IsZero())
	default:
		return r.Status() != transcript.ItemRunning
	}
}

type ItemConsumer func(ItemRecord) (bool, error)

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
	err := c.readSnapshot(ctx, func(tx context.Context) error {
		if history == "" {
			return ErrHistoryChanged
		}
		if err := c.checkHistory(tx, id, history); err != nil {
			return err
		}
		filter := ItemFilter{SessionID: id, HistoryID: history, ItemIDs: []identity.ItemID{itemID}, IncludeChildren: true, Order: transcript.NewestFirst}
		err := c.transcript.WalkItems(tx, filter, ItemPosition{}, 1, func(row ItemRecord) (bool, error) {
			item, found = row, true
			return false, nil
		})
		if err != nil || found {
			return err
		}
		records, err := c.material.ReadInputs(tx, InputQuery{SessionID: id, HistoryID: history, ItemID: itemID})
		if err != nil {
			return err
		}
		if len(records) > 0 && records[0].AppliedAt.IsZero() {
			return ErrItemNotCommitted
		}
		return nil
	})
	return item, found, err
}

func (c *QueryCoordinator) checkHistory(ctx context.Context, id identity.SessionID, history string) error {
	current, err := c.sessions.HistoryID(ctx, id)
	if err != nil {
		return err
	}
	if current != history {
		return ErrHistoryChanged
	}
	return nil
}

func (c *QueryCoordinator) History(ctx context.Context, filter ItemFilter, cursor string, limit int, consume ItemConsumer) (HistoryPage, error) {
	var page HistoryPage
	err := c.itemScope(ctx, filter, func(tx context.Context, filter ItemFilter) error {
		var members []identity.RunID
		next, err := c.readItems(tx, filter, cursor, limit, func(row ItemRecord) (bool, error) {
			accepted, err := consume(row)
			if accepted {
				members = append(members, row.RunID())
			}
			return accepted, err
		})
		if err != nil {
			return err
		}
		page, err = c.around(tx, filter, members)
		page.NextItems = next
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
	for _, record := range page.Runs {
		if !record.Lineage().IsChild() {
			roots = append(roots, record.ID())
		}
	}
	if len(roots) > 0 {
		page.Inputs, err = c.material.ReadInputs(ctx, InputQuery{SessionID: filter.SessionID, HistoryID: filter.HistoryID, UnappliedBy: roots})
	}
	return page, err
}

func (c *QueryCoordinator) Items(ctx context.Context, filter ItemFilter, cursor string, limit int, consume ItemConsumer) (string, error) {
	var next string
	err := c.itemScope(ctx, filter, func(tx context.Context, filter ItemFilter) error {
		var err error
		next, err = c.readItems(tx, filter, cursor, limit, consume)
		return err
	})
	return next, err
}

func (c *QueryCoordinator) itemScope(ctx context.Context, filter ItemFilter, read func(context.Context, ItemFilter) error) error {
	return c.readSnapshot(ctx, func(tx context.Context) error {
		if !filter.SessionID.IsZero() {
			current, err := c.sessions.HistoryID(tx, filter.SessionID)
			if err != nil {
				return err
			}
			if filter.HistoryID != "" && current != filter.HistoryID {
				return ErrHistoryChanged
			}
			filter.HistoryID = current
		}
		if !filter.RunID.IsZero() {
			value, err := c.Run(tx, filter.RunID)
			if err != nil {
				return err
			}
			if value.SessionID() != filter.SessionID {
				return runs.ErrRunNotFound
			}
		}
		return read(tx, filter)
	})
}

func (c *QueryCoordinator) readItems(ctx context.Context, f ItemFilter, cursor string, limit int, consume ItemConsumer) (string, error) {
	namespace := "items.list"
	kinds := slices.Clone(f.Kinds)
	slices.Sort(kinds)
	scope := []string{f.SessionID.String(), f.HistoryID, f.RunID.String(), strconv.FormatBool(f.IncludeChildren), f.Order.String(), strings.Join(kinds, ",")}
	results := !f.ResultsOf.IsZero()
	if results {
		namespace = "items.results"
		scope = append(scope, f.ResultsOf.Ref.String(), f.ResultsOf.Authority.String())
	}
	key, err := pagination.Decode(cursor, namespace, scope)
	if err != nil {
		return "", err
	}
	// Descending ordinal reads are already bounded by the previous page.
	bounded := results || f.Order == transcript.OldestFirst
	var after ItemPosition
	if bounded && len(key) > 0 {
		f.Through, err = strconv.ParseInt(key[len(key)-1], 10, 64)
		if err != nil || f.Through <= 0 {
			return "", pagination.ErrInvalidCursor
		}
		key = key[:len(key)-1]
	}
	if key != nil {
		switch {
		case results && len(key) == 2:
			after.SettledAt, err = strconv.ParseInt(key[0], 10, 64)
			if err != nil {
				return "", pagination.ErrInvalidCursor
			}
			after.ItemID, err = identity.ParseItem(key[1])
			if err != nil {
				return "", pagination.ErrInvalidCursor
			}
		case !results && len(key) == 1:
			after.Ordinal, err = strconv.ParseInt(key[0], 10, 64)
			if err != nil || after.Ordinal <= 0 {
				return "", pagination.ErrInvalidCursor
			}
		default:
			return "", pagination.ErrInvalidCursor
		}
	}
	var last ItemPosition
	count := 0
	more := false
	err = c.transcript.WalkItems(ctx, f, after, limit+1, func(row ItemRecord) (bool, error) {
		if count == limit {
			more = true
			return false, nil
		}
		accepted, err := consume(row)
		if err != nil {
			return false, err
		}
		if !accepted {
			if count == 0 {
				return false, ErrItemExceedsWindow
			}
			more = true
			return false, nil
		}
		count++
		last = row.Position
		return true, nil
	})
	if err != nil || !more {
		return "", err
	}
	key = []string{strconv.FormatInt(last.Ordinal, 10)}
	if results {
		key = []string{strconv.FormatInt(last.SettledAt, 10), last.ItemID.String()}
	}
	if bounded {
		if f.Through == 0 {
			f.Through, err = c.transcript.LastOrdinal(ctx, f.SessionID)
			if err != nil {
				return "", err
			}
		}
		key = append(key, strconv.FormatInt(f.Through, 10))
	}
	return pagination.Encode(namespace, scope, key)
}
