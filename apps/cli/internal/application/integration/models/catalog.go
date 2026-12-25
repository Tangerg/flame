package models

import (
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Catalog lists every model provider, and the models of the connected ones.
type Catalog struct {
	Providers []protocol.Provider
	Models    []protocol.ModelInfo
}

func (c Catalog) Provider(id string) (protocol.Provider, bool) {
	index := c.index(id)
	if index < 0 {
		return protocol.Provider{}, false
	}
	return c.Providers[index], true
}

// Adopt takes the state that a change to a provider returned.
func (c Catalog) Adopt(changed protocol.Provider) {
	if index := c.index(changed.ID); index >= 0 {
		c.Providers[index] = changed
	}
}

func (c Catalog) index(id string) int {
	return slices.IndexFunc(c.Providers, func(provider protocol.Provider) bool { return provider.ID == id })
}

// Connected reports whether any provider is.
func (c Catalog) Connected() bool { return slices.ContainsFunc(c.Providers, Connected) }

// Connected reports whether the models of a provider can be used.
func Connected(provider protocol.Provider) bool { return provider.Enabled && provider.Configured }
