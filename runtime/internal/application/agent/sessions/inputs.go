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
	ItemID        identity.ItemID
	RootRunID     identity.RunID
	Sequence      int64
	Body          transcript.UserMessageBody
	AcceptedAt    time.Time
	AppliedAt     time.Time
	RootUpdatedAt time.Time
	Outcome       runoutcome.Kind
	Evidence      InputEvidence
}

func (i InputRecord) AwaitingResponse() bool {
	return i.Evidence != InputIncluded && i.Outcome == ""
}

// A receipt proves admission. Only a committed user Item proves application.
// Waiting and resuming in a new Segment keep the original input eligible.
func (i InputRecord) Disposition() InputDisposition {
	if !i.AppliedAt.IsZero() {
		return AppliedInput
	}
	if i.Outcome != "" {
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

func (c *QueryCoordinator) Input(ctx context.Context, sessionID identity.SessionID, historyID string, itemID identity.ItemID) (InputRecord, error) {
	if historyID == "" {
		return InputRecord{}, ErrHistoryChanged
	}
	return c.material.ReadInput(ctx, sessionID, historyID, itemID)
}

func (c *QueryCoordinator) InputAttachment(ctx context.Context, id identity.SessionID, history string, itemID identity.ItemID, part int) (transcript.ContentBlock, error) {
	var block transcript.ContentBlock
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.sessions.CheckHistory(ctx, id, history); err != nil {
			return err
		}
		var err error
		block, err = c.transcript.InputAttachment(ctx, id, itemID, part)
		return err
	})
	return block, err
}
