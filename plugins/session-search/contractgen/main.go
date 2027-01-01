package main

import (
	"github.com/Tangerg/flame/plugins/session-search/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	find, err := frame.NewTypedMethod[wire.FindInput, wire.FindResult](frame.MethodConfig{
		Name: wire.Find, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Find what was said in Sessions. A message has to contain every word of the query, also as the beginning of a longer one. Each Session appears once with its newest match, newest first, at most 20 of them.",
	})
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.session-search.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, find.Method())
}
