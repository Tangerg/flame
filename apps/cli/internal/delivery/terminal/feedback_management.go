package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (a *app) recordLatestFeedback(source protocol.Source, argument string) error {
	payload := strings.TrimSpace(argument)
	if payload == "" {
		return errors.New("provide the feedback payload as JSON")
	}
	key := a.lifecycle.state.current.Key()
	if !a.tasks.application(feedbackOperation,
		func(ctx context.Context) (string, error) {
			return a.runtime.RecordLatestFeedback(ctx, key, source, []byte(payload))
		},
		func(itemID string, err error) {
			if err != nil {
				a.message("record feedback failed: " + err.Error())
				return
			}
			a.message("feedback recorded" + format.Separator + "assistant item " + shortIdentity(itemID))
		},
	) {
		return feedbackOperation.busy()
	}
	a.status.notify("recording feedback")
	return nil
}
