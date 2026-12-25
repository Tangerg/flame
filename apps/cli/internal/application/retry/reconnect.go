package retry

import (
	"context"
	"errors"
	"time"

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
	if errors.Is(failure, conversation.ErrCommandInProgress) {
		delay = time.Second
	}
	return delay, true, nil
}

func IsReconnectable(err error) bool {
	return errors.Is(err, conversation.ErrDisconnected) || errors.Is(err, conversation.ErrCommandInProgress)
}

// UntilReached repeats a read until the Runtime answers it. The answer can be
// a refusal.
func UntilReached[T any](read func(context.Context) (T, error)) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		for failures := 1; ; failures++ {
			value, err := read(ctx)
			delay, again, delayErr := ReconnectDelay(failures, err)
			if delayErr != nil {
				return value, errors.Join(err, delayErr)
			}
			if !again {
				return value, err
			}
			if err := Wait(ctx, delay); err != nil {
				return value, err
			}
		}
	}
}
