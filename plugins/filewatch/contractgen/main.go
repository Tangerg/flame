package main

import (
	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	"github.com/Tangerg/flame/plugins/filewatch/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	getMethod, err := frame.NewTypedMethod[struct{}, filewatch.Snapshot](frame.MethodConfig{Name: "flame.filewatch/get.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read this installation's single persistent file trigger and configuration revision."})
	if err != nil {
		return nil, err
	}
	configureMethod, err := frame.NewTypedMethod[wire.ConfigureInput, filewatch.Snapshot](frame.MethodConfig{Name: "flame.filewatch/configure.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Replace or rearm the trigger at its current revision; omitting trigger disables observation. Configuration acceptance does not claim a live watch. Captured work remains immutable."})
	if err != nil {
		return nil, err
	}
	statusMethod, err := frame.NewTypedMethod[struct{}, filewatch.Status](frame.MethodConfig{Name: "flame.filewatch/status.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Inspect the actual background observation revision and failures. A failed watch requires explicit configuration rearm. What it retained before still starts."})
	if err != nil {
		return nil, err
	}
	eventsMethod, err := frame.NewTypedMethod[struct{}, []filewatch.Header](frame.MethodConfig{Name: "flame.filewatch/events.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read at most 256 retained observation headers, newest first. A destination names the Run that Runtime started, not that it completed. A refusal says why none will start. An observation with neither is pending and is never pruned."})
	if err != nil {
		return nil, err
	}
	eventMethod, err := frame.NewTypedMethod[wire.EventInput, filewatch.Event](frame.MethodConfig{Name: "flame.filewatch/event.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read one retained observation and its complete original dispatch capture."})
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.filewatch.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation}, getMethod.Method(), configureMethod.Method(), statusMethod.Method(), eventsMethod.Method(), eventMethod.Method())
}
