package main

import (
	"github.com/Tangerg/flame/plugins/modelrouter/internal/routing"
	"github.com/Tangerg/flame/plugins/modelrouter/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	get, err := frame.NewTypedMethod[struct{}, routing.Snapshot](frame.MethodConfig{Name: "flame.model-router/get-policy.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Inspect the private routing policy and revision before editing."})
	if err != nil {
		return nil, err
	}
	replace, err := frame.NewTypedMethod[wire.ReplaceInput, routing.Snapshot](frame.MethodConfig{Name: "flame.model-router/replace-policy.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Replace the routing policy at the inspected revision. Each use has at most one exact target and an optional caller-envelope ceiling."})
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.model-router.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation}, get.Descriptor(), replace.Descriptor())
}
