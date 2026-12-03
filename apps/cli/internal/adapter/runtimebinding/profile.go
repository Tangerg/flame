package runtimebinding

import (
	"maps"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) Discovery() protocol.DiscoverResponse { return cloneDiscovery(r.discovery) }

func (r *Connection) ClientCapabilities() *protocol.ClientCapabilities {
	return cloneClientCapabilities(r.meta.ClientCapabilities)
}

func (r *Connection) IdempotencyLimits() protocol.IdempotencyLimits {
	return r.discovery.Capabilities.Limits.Idempotency
}

func (r *Connection) SupportsFeature(feature string) bool {
	return len(protocol.MissingFeatureRequirements(r.discovery.Capabilities.Features, r.meta.ClientCapabilities, feature)) == 0
}

func (r *Connection) AvailableFeatureNames() []string {
	var names []string
	for name := range r.discovery.Capabilities.Features {
		if r.SupportsFeature(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func cloneDiscovery(discovery protocol.DiscoverResponse) protocol.DiscoverResponse {
	capabilities := &discovery.Capabilities
	capabilities.RunEvents = slices.Clone(capabilities.RunEvents)
	capabilities.RuntimeTopics = slices.Clone(capabilities.RuntimeTopics)
	capabilities.StreamingMethods = slices.Clone(capabilities.StreamingMethods)
	capabilities.Features = maps.Clone(capabilities.Features)
	if maximum := capabilities.Limits.MaxConcurrentRuns; maximum != nil {
		capabilities.Limits.MaxConcurrentRuns = new(*maximum)
	}
	return discovery
}

func cloneClientCapabilities(client *protocol.ClientCapabilities) *protocol.ClientCapabilities {
	if client == nil {
		return nil
	}
	cloned := *client
	cloned.Features = maps.Clone(client.Features)
	cloned.InterruptTypes = slices.Clone(client.InterruptTypes)
	cloned.ExcludedEphemeralEvents = slices.Clone(client.ExcludedEphemeralEvents)
	return &cloned
}
