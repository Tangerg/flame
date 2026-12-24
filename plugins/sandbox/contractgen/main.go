package main

import (
	"github.com/Tangerg/flame/plugins/sandbox/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	limits, err := frame.NewTypedMethod[struct{}, wire.Limits](frame.MethodConfig{Name: "flame.sandbox/limits.v2", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Inspect native backend availability and the actual script, timeout and retained-output limits. Availability does not substitute for successful confinement at execution."})
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.sandbox.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation}, limits.Method())
}
