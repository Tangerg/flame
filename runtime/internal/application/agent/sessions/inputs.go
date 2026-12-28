package sessions

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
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

// InputEvidence is what the model call carrying an input has recorded.
// The zero value means there is no record of dispatch.
type InputEvidence string

const (
	InputDispatched InputEvidence = "sent"
	InputIncluded   InputEvidence = "included"
)

type InputRecord struct {
	ItemID         identity.ItemID
	RootRunID      identity.RunID
	Sequence       int64
	Origin         transcript.UserInputOrigin
	AcceptedAt     time.Time
	AppliedAt      time.Time
	RootFinishedAt time.Time
	Outcome        runoutcome.Kind
	Blocks         []transcript.ContentBlock
	Evidence       InputEvidence
}

func (i InputRecord) AwaitingResponse() bool {
	return i.Evidence != InputIncluded && i.RootFinishedAt.IsZero()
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
	SessionID identity.SessionID
	HistoryID string
	ItemID    identity.ItemID
	// UnappliedBy selects the inputs of these roots that are not in the history.
	UnappliedBy []identity.RunID
}

func (c *QueryCoordinator) Input(ctx context.Context, sessionID identity.SessionID, historyID string, itemID identity.ItemID) (InputRecord, error) {
	if historyID == "" {
		return InputRecord{}, ErrHistoryChanged
	}
	inputs, err := c.material.ReadInputs(ctx, InputQuery{SessionID: sessionID, HistoryID: historyID, ItemID: itemID})
	if err != nil {
		return InputRecord{}, err
	}
	if len(inputs) == 0 {
		return InputRecord{}, ErrInputUnavailable
	}
	return inputs[0], nil
}
