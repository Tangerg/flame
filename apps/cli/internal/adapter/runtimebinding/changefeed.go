package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) SupportsTopic(topic protocol.RuntimeTopic) bool {
	return slices.Contains(r.discovery.Capabilities.RuntimeTopics, topic)
}

func (r *Connection) admitSubscription(subscription changefeed.Subscription) error {
	if len(subscription.Watches) != 0 {
		if err := r.requireFeature(protocol.FeatureFileWatch); err != nil {
			return err
		}
	}
	limits := r.discovery.Capabilities.Limits.RuntimeSubscription
	if limits.MaxTopics > 0 && len(subscription.Topics) > limits.MaxTopics {
		return fmt.Errorf("runtime change subscription has %d topics; maximum is %d", len(subscription.Topics), limits.MaxTopics)
	}
	if limits.MaxWatches > 0 && len(subscription.Watches) > limits.MaxWatches {
		return fmt.Errorf("runtime change subscription has %d watches; maximum is %d", len(subscription.Watches), limits.MaxWatches)
	}
	for _, topic := range subscription.Topics {
		if !r.SupportsTopic(topic) {
			return errors.New("runtime does not support change topic " + string(topic))
		}
	}
	return nil
}

func (r *Connection) Subscribe(ctx context.Context, subscription changefeed.Subscription) (changefeed.EventStream, error) {
	if err := subscription.Validate(); err != nil {
		return nil, err
	}
	if err := r.admitSubscription(subscription); err != nil {
		return nil, err
	}
	subscription.Topics = slices.Clone(subscription.Topics)
	subscription.Watches = slices.Clone(subscription.Watches)
	wire := protocol.RuntimeSubscribeRequest{
		Topics:  subscription.Topics,
		Watches: make([]protocol.WatchSpec, 0, len(subscription.Watches)),
	}
	for _, watch := range subscription.Watches {
		wire.Watches = append(wire.Watches, protocol.WatchSpec{
			WatchID: watch.ID, Workspace: protocol.WorkspaceRef{Path: watch.Workspace},
		})
	}
	ack, events, err := r.client.SubscribeRuntime(ctx, wire, r.changeSubscriptionOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	if ack == nil || events == nil {
		return nil, runtimeContractViolation("subscribe runtime changes returned an incomplete stream")
	}
	return func(yield func(changefeed.Event, error) bool) {
		for event, err := range events {
			if err != nil {
				yield(changefeed.Event{}, classifyError(err))
				return
			}
			projected := projectRuntimeEvent(event)
			if err := subscription.ValidateEvent(projected); err != nil {
				yield(changefeed.Event{}, runtimeContractViolation("runtime change event cannot be projected: %v", err))
				return
			}
			if !yield(projected, nil) {
				return
			}
		}
	}, nil
}

func projectRuntimeEvent(event protocol.RuntimeEvent) changefeed.Event {
	projected := changefeed.Event{
		Type: event.Type, Sequence: event.Sequence, WatchID: event.WatchID,
		Paths: slices.Clone(event.Paths), SessionIDs: slices.Clone(event.SessionIDs),
		RunIDs: slices.Clone(event.RunIDs), Topics: slices.Clone(event.Topics), WatchIDs: slices.Clone(event.WatchIDs),
	}
	if event.Workspace != nil {
		projected.Workspace = event.Workspace.Path
	}
	return projected
}
