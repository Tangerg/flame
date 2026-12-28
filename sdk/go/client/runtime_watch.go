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
// missed, and then every event on topics or resync. It opens the subscription
// again after it was lost. A Runtime that asks to wait, as one that is shutting
// down does, has not failed; every other failure is passed to failed, and a
// refusal or a closed client ends the observation.
func (r *Client) WatchRuntimeTopics(ctx context.Context, topics []protocol.Topic, changed func(protocol.CatalogEvent), failed func(error)) {
	topics = protocol.CloneTopics(topics)
	failures := 0
	for {
		opened, err := r.watchRuntimeTopics(ctx, topics, changed)
		if ctx.Err() != nil {
			return
		}
		if opened {
			failures = 0
		}
		delay := min(time.Second<<min(failures, 5), maxWatchRetry)
		failure, answered := errors.AsType[protocol.Failure](err)
		if answered && failure.Problem().Recovery == protocol.RecoverWait {
			delay = max(delay, time.Duration(failure.Problem().RetryAfterMS)*time.Millisecond)
		} else {
			failed(err)
			if answered || errors.Is(err, ErrClosed) {
				return
			}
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
