package mutation

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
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
	return errors.Is(err, conversation.ErrDisconnected) ||
		errors.Is(err, conversation.ErrCommandInProgress) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}

func OutcomeUnknown(err error) bool {
	return AcknowledgementUncertain(err) ||
		errors.Is(err, conversation.ErrCommandConflict) ||
		errors.Is(err, authoring.ErrCommandNotDispatched) ||
		errors.Is(err, authoring.ErrCommandInputUnavailable) ||
		errors.Is(err, authoring.ErrCommandOutcomeUnknown) ||
		errors.Is(err, conversation.ErrCommandStoreMismatch) ||
		errors.Is(err, ErrReplayGuaranteeUnavailable)
}

func Submit[T any](ctx context.Context, policy ReplayPolicy, guard authoring.ReplayGuard, dispatch func(context.Context) (T, error)) (T, error) {
	if err := policy.Admit(guard); err != nil {
		var zero T
		return zero, err
	}
	return dispatch(ctx)
}
