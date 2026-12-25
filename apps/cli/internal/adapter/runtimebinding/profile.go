package runtimebinding

import (
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) Discovery() protocol.DiscoverResponse { return cloneDiscovery(r.discovery) }

// OnThisMachine reports that a path means the same folder to Runtime and to
// this process.
func (r *Connection) OnThisMachine() bool { return r.loopback }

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
