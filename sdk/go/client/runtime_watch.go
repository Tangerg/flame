package client

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const maxWatchRetry = 30 * time.Second

// WatchRuntimeTopics passes changed a resync of topics each time its
// subscription opens, so a change committed while none was open cannot be
// missed, and then every event on topics or resync. A failed subscription is
// reported to failed. A terminal refusal stops observation. A reconnectable
// failure waits for both local backoff and any delay specified by Runtime.
func (r *Client) WatchRuntimeTopics(ctx context.Context, topics []protocol.Topic, changed func(protocol.CatalogEvent), failed func(error)) {
	failures := 0
	for {
		opened, err := r.watchRuntimeTopics(ctx, topics, changed)
		if ctx.Err() != nil {
			return
		}
		if opened {
			failures = 0
		}
		failed(err)
		delay := min(time.Second<<min(failures, 5), maxWatchRetry)
		if terminal, ok := errors.AsType[*protocol.StreamError](err); ok && !terminal.Reconnect {
			return
		}
		if failure, ok := errors.AsType[protocol.Failure](err); ok {
			problem := failure.Problem()
			if problem.Recovery != protocol.RecoverWait {
				return
			}
			delay = max(delay, time.Duration(problem.RetryAfterMS)*time.Millisecond)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		failures++
	}
}

func (r *Client) watchRuntimeTopics(ctx context.Context, topics []protocol.Topic, changed func(protocol.CatalogEvent)) (opened bool, err error) {
	start, events, err := r.WatchRuntime(ctx, protocol.WatchRuntimeRequest{Topics: topics})
	if err != nil {
		return false, err
	}
	changed(protocol.CatalogEvent{Resync: &protocol.CatalogResync{Topics: start.Topics, Reason: protocol.ResyncGap}})
	for event, err := range events {
		if err != nil {
			return true, err
		}
		changed(event)
	}
	return true, errors.New("client: Runtime subscription ended")
}
