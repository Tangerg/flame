package retry

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

const reconnectBaseDelay = 50 * time.Millisecond

func ReconnectDelay(n int, failure error) (time.Duration, bool, error) {
	if !IsReconnectable(failure) {
		return 0, false, nil
	}
	delay, err := (Backoff{base: reconnectBaseDelay, maximum: time.Second}).Delay(n)
	if err != nil {
		return 0, false, err
	}
	if errors.Is(failure, mutation.ErrInProgress) {
		delay = time.Second
	}
	return delay, true, nil
}

func IsReconnectable(err error) bool {
	return errors.Is(err, conversation.ErrDisconnected) || errors.Is(err, mutation.ErrInProgress)
}

// Mode applies to individual requests within a longer operation. Retrying the
// whole operation could change its input or repeat a completed step.
type Mode uint8

const (
	Once Mode = iota
	Reconnect
)

func (m Mode) Do[T any](ctx context.Context, request func(context.Context) (T, error)) (T, error) {
	if m == Reconnect {
		return UntilReached(request)(ctx)
	}
	return request(ctx)
}

// UntilReached repeats a request until the Runtime answers it. The answer can
// be a refusal. When the wait is given up, the last failure still tells whether
// a command may have taken effect.
func UntilReached[T any](request func(context.Context) (T, error)) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		for failures := 1; ; failures++ {
			value, err := request(ctx)
			delay, again, delayErr := ReconnectDelay(failures, err)
			if delayErr != nil {
				return value, errors.Join(err, delayErr)
			}
			if !again {
				return value, err
			}
			if givenUp := Wait(ctx, delay); givenUp != nil {
				return value, errors.Join(err, givenUp)
			}
		}
	}
}
