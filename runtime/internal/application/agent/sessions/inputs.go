package sessions

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

var (
	ErrHistoryChanged   = errors.New("sessions: history has been replaced")
	ErrInputUnavailable = errors.New("sessions: input is unavailable")
)

type InputDisposition string

const (
	PendingInput    InputDisposition = "pending"
	AppliedInput    InputDisposition = "applied"
	NotAppliedInput InputDisposition = "notApplied"
)

type InputRecord struct {
	ItemID           identity.ItemID
	RootRunID        identity.RunID
	Sequence         int64
	Origin           transcript.UserInputOrigin
	AcceptedAt       time.Time
	AppliedAt        time.Time
	RootFinishedAt   time.Time
	Outcome          runoutcome.Kind
	Blocks           []transcript.ContentBlock
	DispatchRecorded bool
	ResponseRecorded bool
}

// A receipt proves admission. Only a committed user Item proves application.
// Waiting and resuming in a new Segment keep the original input eligible.
func (i InputRecord) Disposition() InputDisposition {
	if !i.AppliedAt.IsZero() {
		return AppliedInput
	}
	if !i.RootFinishedAt.IsZero() {
		return NotAppliedInput
	}
	return PendingInput
}

func (i InputRecord) RejectionReason() string {
	if i.Disposition() != NotAppliedInput {
		return ""
	}
	if i.Outcome == runoutcome.Canceled {
		return "cancelled"
	}
	if i.Outcome == runoutcome.Lost {
		return "recovery_failed"
	}
	return "root_ended"
}

type InputQuery struct {
	SessionID   identity.SessionID
	HistoryID   string
	RootRunID   identity.RunID
	ItemID      identity.ItemID
	Disposition InputDisposition
	After       int64
	Limit       int
}

func (c *QueryCoordinator) Input(ctx context.Context, sessionID identity.SessionID, historyID string, itemID identity.ItemID) (InputRecord, error) {
	if historyID == "" {
		return InputRecord{}, ErrHistoryChanged
	}
	inputs, err := c.material.ReadInputs(ctx, InputQuery{SessionID: sessionID, HistoryID: historyID, ItemID: itemID, Limit: 1})
	if err != nil {
		return InputRecord{}, err
	}
	if len(inputs) == 0 {
		return InputRecord{}, ErrInputUnavailable
	}
	return inputs[0], nil
}

func (c *QueryCoordinator) Inputs(ctx context.Context, query InputQuery, size int, cursor string) (pagination.Page[InputRecord], error) {
	const namespace = "inputs.list"
	var empty pagination.Page[InputRecord]
	if query.HistoryID == "" {
		return empty, ErrHistoryChanged
	}
	filters := []string{query.SessionID.String(), query.HistoryID, query.RootRunID.String(), string(query.Disposition)}
	key, err := pagination.Decode(cursor, namespace, filters)
	if err != nil {
		return empty, err
	}
	if key != nil {
		if len(key) != 1 {
			return empty, pagination.ErrInvalidCursor
		}
		query.After, err = strconv.ParseInt(key[0], 10, 64)
		if err != nil || query.After <= 0 {
			return empty, pagination.ErrInvalidCursor
		}
	}
	query.Limit = size + 1
	records, err := c.material.ReadInputs(ctx, query)
	if err != nil {
		return empty, err
	}
	return pagination.PageOf(records, size, namespace, filters, func(i InputRecord) []string { return []string{strconv.FormatInt(i.Sequence, 10)} })
}
