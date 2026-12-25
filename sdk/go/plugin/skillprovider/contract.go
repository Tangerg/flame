// Package skillprovider defines the plugin that proposes Skills, keeps their
// reviews and chooses between their sources.
package skillprovider

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

const Reference = "flame.skills.v1"

type Skill struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Instructions string `json:"instructions"`
}

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation},
	proposeMethod, reviewsMethod, reviewMethod, approveMethod, rejectMethod, discoverMethod,
)

func Contract() (*plugincontract.Capability, error) { return published() }
