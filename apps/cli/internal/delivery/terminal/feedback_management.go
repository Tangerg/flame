package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (a *app) recordLatestFeedback(source protocol.Source, argument string) error {
	payload := strings.TrimSpace(argument)
	if payload == "" {
		return errors.New("provide the feedback payload as JSON")
	}
	key := a.lifecycle.state.current.Key()
	if !a.tasks.announcing(a.status, "recording the feedback").application(feedbackOperation,
		func(ctx context.Context) (string, error) {
			return a.runtime.RecordLatestFeedback(ctx, key, source, []byte(payload))
		},
		func(itemID string, err error) {
			if err != nil {
				warnFailed(a.status, "record the feedback", err)
				return
			}
			a.status.tell("recorded the feedback")
		},
	) {
		return feedbackOperation.busy()
	}
	return nil
}
