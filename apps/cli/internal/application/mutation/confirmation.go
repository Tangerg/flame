package mutation

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var ErrReplayGuaranteeUnavailable = errors.New("mutation replay guarantee is unavailable")

const (
	acknowledgementRetryBase    = 50 * time.Millisecond
	acknowledgementRetryMaximum = time.Second
)

func AcknowledgementBackoff() retry.Backoff {
	backoff, err := retry.NewBackoff(acknowledgementRetryBase, acknowledgementRetryMaximum)
	if err != nil {
		panic("invalid static acknowledgement backoff: " + err.Error())
	}
	return backoff
}

// The zero value is invalid so an uninitialized result cannot be mistaken for a
// deliberately preserved unknown outcome.
type Outcome string

const (
	Unknown   Outcome = "unknown"
	Rejected  Outcome = "rejected"
	Confirmed Outcome = "confirmed"
)

func (o Outcome) Valid() bool {
	switch o {
	case Unknown, Rejected, Confirmed:
		return true
	default:
		return false
	}
}

func (o Outcome) String() string { return string(o) }

func (p ReplayPolicy) Admit(guard authoring.ReplayGuard) error {
	if !p.Replayable(guard) {
		return ErrReplayGuaranteeUnavailable
	}
	return nil
}

func AcknowledgementUncertain(err error) bool {
	return errors.Is(err, authoring.ErrCommandOutcomeUnknown) ||
		errors.Is(err, conversation.ErrDisconnected) ||
		errors.Is(err, conversation.ErrCommandInProgress) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}

func OutcomeUnknown(err error) bool {
	return AcknowledgementUncertain(err) ||
		errors.Is(err, conversation.ErrCommandConflict) ||
		errors.Is(err, authoring.ErrCommandNotDispatched) ||
		errors.Is(err, authoring.ErrCommandInputUnavailable) ||
		errors.Is(err, conversation.ErrCommandStoreMismatch) ||
		errors.Is(err, ErrReplayGuaranteeUnavailable)
}

// A saved intent may only be resubmitted after a matching scope and
// explicit absence. A receipt can be read after the replay guarantee ends.
type Delivery uint8

const (
	Initial Delivery = iota + 1
	Resume
	ObserveOnly
	RetireIfAbsent
)

func (p ReplayPolicy) Delivery(guard authoring.ReplayGuard, retained bool) (Delivery, error) {
	if !p.SameStore(guard) {
		return 0, ErrReplayGuaranteeUnavailable
	}
	if retained {
		if !p.Replayable(guard) {
			return ObserveOnly, nil
		}
		return Resume, nil
	}
	if err := p.Admit(guard); err != nil {
		return 0, err
	}
	return Initial, nil
}

func DefinitelyRejected(err error) bool {
	if errors.Is(err, authoring.ErrCommandOutcomeUnknown) {
		return false
	}
	if failure, ok := errors.AsType[protocol.Failure](err); ok {
		return failure.Problem().Recorded != nil
	}
	return false
}
