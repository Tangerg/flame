package runtimebinding

import (
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) Discovery() protocol.DiscoverResponse { return cloneDiscovery(r.discovery) }

func (r *Connection) ClientCapabilities() *protocol.ClientCapabilities {
	return r.meta.ClientCapabilities.Clone()
}

func (r *Connection) IdempotencyLimits() protocol.IdempotencyLimits {
	return protocol.IdempotencyLimits{Namespace: r.discovery.Scope, RetentionSeconds: int(r.discovery.Limits.ReceiptMs / 1000)}
}

func (r *Connection) SupportsFeature(feature string) bool {
	return len(protocol.MissingFeatureRequirements(r.discovery.ServerCapabilities.Features, r.meta.ClientCapabilities, feature)) == 0
}

func (r *Connection) AvailableFeatureNames() []string {
	var names []string
	for name := range r.discovery.ServerCapabilities.Features {
		if r.SupportsFeature(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func cloneDiscovery(discovery protocol.DiscoverResponse) protocol.DiscoverResponse {
	discovery.Methods = slices.Clone(discovery.Methods)
	capabilities := &discovery.ServerCapabilities
	capabilities.RunEvents = slices.Clone(capabilities.RunEvents)
	capabilities.RuntimeTopics = slices.Clone(capabilities.RuntimeTopics)
	capabilities.StreamingMethods = slices.Clone(capabilities.StreamingMethods)
	capabilities.Features = maps.Clone(capabilities.Features)
	if maximum := capabilities.Limits.MaxConcurrentRuns; maximum != nil {
		capabilities.Limits.MaxConcurrentRuns = new(*maximum)
	}
	return discovery
}
