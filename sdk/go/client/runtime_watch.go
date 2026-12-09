package client

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const maxWatchRetry = 30 * time.Second

// WatchRuntimeTopics passes changed a resync of topics each time its
// subscription opens, so a change committed while none was open cannot be
// missed, and then every event on topics or resync. A failed subscription is
// reported to failed and reopened with backoff. It returns when ctx ends.
func (r *Client) WatchRuntimeTopics(ctx context.Context, topics []protocol.RuntimeTopic, changed func(protocol.RuntimeEvent), failed func(error)) {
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
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(time.Second<<min(failures, 5), maxWatchRetry)):
		}
		failures++
	}
}

func (r *Client) watchRuntimeTopics(ctx context.Context, topics []protocol.RuntimeTopic, changed func(protocol.RuntimeEvent)) (opened bool, err error) {
	_, events, err := r.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{Topics: topics}, protocol.SubscriptionOptions{})
	if err != nil {
		return false, err
	}
	changed(protocol.RuntimeEvent{Type: protocol.RuntimeResync, Topics: topics})
	for event, err := range events {
		if err != nil {
			return true, err
		}
		if event.Type == protocol.RuntimeResync || slices.Contains(topics, protocol.RuntimeTopic(event.Type)) {
			changed(event)
		}
	}
	return true, errors.New("client: Runtime subscription ended")
}
