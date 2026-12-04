package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/codemode"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func (c *CommandCalls) ResolveScriptTool(ctx context.Context, source extension.ContributionSource, activations []plugin.Activation) (toolset.ScriptTool, error) {
	contract, err := codemode.Contract()
	if err != nil {
		return toolset.ScriptTool{}, err
	}
	var binding plugins.ContributionBinding
	var found bool
	if source == (extension.ContributionSource{}) {
		binding, found, err = plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
		if err == nil && found {
			var activation plugin.Activation
			activation, err = c.pool.AwaitInstallationActivation(ctx, binding.ServerID)
			if err == nil {
				binding.Activation, err = plugins.OriginalActivation([]plugin.Activation{activation}, binding.InstallationID, binding.Digest, binding.ServerName)
			}
		}
		if errors.Is(err, plugin.ErrUnavailable) {
			return toolset.ScriptTool{}, nil
		}
	} else {
		binding, found, err = plugins.CapturedContribution(ctx, c.framework, c.installations, contract, source)
		if errors.Is(err, plugin.ErrUnavailable) || err == nil && !found {
			return toolset.ScriptTool{}, errors.Join(plugin.ErrStale, err)
		}
		if err == nil {
			binding.Activation, err = plugins.OriginalActivation(activations, binding.InstallationID, binding.Digest, binding.ServerName)
		}
	}
	if err != nil || !found {
		return toolset.ScriptTool{}, err
	}
	tool, err := toolset.NewScriptTool(c.useScriptEngine(binding, contract))
	if err != nil {
		return toolset.ScriptTool{}, err
	}
	return toolset.ScriptTool{Tool: tool, Source: binding.ContributionSource(), Activation: binding.Activation}, nil
}

func (c *CommandCalls) useScriptEngine(binding plugins.ContributionBinding, contract *plugincontract.Capability) toolset.ScriptRunner {
	return func(ctx context.Context, input codemode.Request, invoke func(context.Context, codemode.ToolRequest) (codemode.Settlement, error)) (_ codemode.Outcome, returned error) {
		calling, err := enterContributionPhase(ctx, binding)
		if err != nil {
			return codemode.Outcome{}, err
		}
		borrowed, err := borrowContribution(calling, c.pool, binding)
		if err != nil {
			return codemode.Outcome{}, err
		}
		defer func() { returned = errors.Join(returned, borrowed.Close()) }()
		calling = borrowed.Context()
		invocation, err := operation.Capture(calling, framecall.Target{Scope: string(extension.ComponentScopeSession), Reference: executionctx.SessionID(calling).String()})
		if err != nil {
			return codemode.Outcome{}, err
		}
		calling, err = pluginmcp.WithInvocation(calling, invocation)
		if err != nil {
			return codemode.Outcome{}, err
		}
		session := borrowed.Session()
		callbackMethod, err := codemode.ToolMethod()
		if err != nil {
			return codemode.Outcome{}, err
		}
		callback, err := pluginmcp.NewCallback(callbackMethod, nil, func(ctx context.Context, request pluginmcp.Command[codemode.ToolRequest]) (codemode.Settlement, error) {
			return invoke(ctx, request.Input)
		})
		if err != nil {
			return codemode.Outcome{}, err
		}
		metadata, revoke, err := c.pool.OpenCallbacks(calling, binding.ServerID, session, codemode.ResultBytes+1024, callback)
		if err != nil {
			return codemode.Outcome{}, err
		}
		defer revoke()
		exported, err := pluginmcp.NewCapabilityBinding(session, binding.Export, contract)
		if err != nil {
			return codemode.Outcome{}, err
		}
		method, err := codemode.RunMethod()
		if err != nil {
			return codemode.Outcome{}, err
		}
		bound, err := method.Bind(exported)
		if err != nil {
			return codemode.Outcome{}, err
		}
		return bound.CallWithMetadata(calling, input, metadata)
	}
}
