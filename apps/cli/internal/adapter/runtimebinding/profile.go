package runtimebinding

import (
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) Discovery() protocol.DiscoverResponse { return cloneDiscovery(r.discovery) }

func (r *Connection) OnThisMachine() bool { return r.target.OnThisMachine() }

func (r *Connection) SupportsFeature(feature string) bool {
	return slices.Contains(r.discovery.Features, feature)
}

func cloneDiscovery(discovery protocol.DiscoverResponse) protocol.DiscoverResponse {
	discovery.Methods = slices.Clone(discovery.Methods)
	capabilities := &discovery.ServerCapabilities
	capabilities.Features = slices.Clone(capabilities.Features)
	capabilities.Limits.UploadBytes = maps.Clone(capabilities.Limits.UploadBytes)
	discovery.WorkspaceAccess.Roots = slices.Clone(discovery.WorkspaceAccess.Roots)
	if discovery.Actor.Source != nil {
		discovery.Actor.Source = new(*discovery.Actor.Source)
	}
	return discovery
}
