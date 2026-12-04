package main

import (
	"context"
	"errors"

	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func (l *library) captureBindings(setup pluginmcp.Setup) {
	bindings := make(map[string]map[string]pluginmcp.SetupBinding)
	for _, contribution := range setup.Contributions() {
		if contribution.ID != "knowledgebase-operations" {
			continue
		}
		for _, dependency := range contribution.Requires {
			installations := make(map[string]pluginmcp.SetupBinding, len(dependency.Bindings))
			for _, binding := range dependency.Bindings {
				installations[binding.InstallationID] = binding
			}
			bindings[dependency.ID] = installations
		}
	}
	l.bindingsMu.Lock()
	l.bindings = bindings
	l.bindingsMu.Unlock()
}

func (l *library) dependency(requirement, installation string) (pluginmcp.SetupBinding, bool) {
	l.bindingsMu.RLock()
	defer l.bindingsMu.RUnlock()
	binding, present := l.bindings[requirement][installation]
	return binding, present
}

func callDependency[Input, Output any](ctx context.Context, binding pluginmcp.SetupBinding, published *plugincontract.Capability, method *pluginmcp.Method[Input, Output], input Input) (result Output, resultErr error) {
	ref, err := pluginmcp.CallbackFromContext(ctx)
	if err != nil {
		return result, err
	}
	client, err := runtimeclient.ConnectCallback(ctx, ref)
	if err != nil {
		return result, err
	}
	defer func() { resultErr = errors.Join(resultErr, client.Close()) }()
	call, err := runtimeclient.BindPluginMethod(client, runtimeclient.PluginBinding{
		InstallationID: binding.InstallationID, Digest: binding.Digest,
		Contribution: binding.Contribution, Contract: published,
		Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: binding.InstallationID},
	}, method)
	if err != nil {
		return result, err
	}
	return call.Call(ctx, input, protocol.PluginCallOptions{})
}
