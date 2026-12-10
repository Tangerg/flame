package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	frame "github.com/Tangerg/frame/sdk/go"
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
			activation, err = c.backends.Activation(ctx, binding.ServerID)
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
	tool, err := toolset.NewScriptTool(c.useScriptEngine(binding))
	if err != nil {
		return toolset.ScriptTool{}, err
	}
	return toolset.ScriptTool{Tool: tool, Source: binding.ContributionSource(), Activation: binding.Activation}, nil
}

func (c *CommandCalls) useScriptEngine(binding plugins.ContributionBinding) toolset.ScriptRunner {
	return func(ctx context.Context, input codemode.Request, invoke func(context.Context, codemode.ToolRequest) (codemode.Settlement, error)) (_ codemode.Outcome, returned error) {
		run, err := codemode.RunMethod()
		if err != nil {
			return codemode.Outcome{}, err
		}
		call, err := codemode.ToolMethod()
		if err != nil {
			return codemode.Outcome{}, err
		}
		tools, err := call.ImplementQuery(invoke)
		if err != nil {
			return codemode.Outcome{}, err
		}
		calling, err := enterContributionPhase(ctx, binding)
		if err != nil {
			return codemode.Outcome{}, err
		}
		borrowed, err := borrowContribution(calling, c.backends, binding)
		if err != nil {
			return codemode.Outcome{}, err
		}
		defer func() { returned = errors.Join(returned, borrowed.Close()) }()
		invocation, err := operation.Capture(calling, framecall.Target{Scope: string(extension.ComponentScopeSession), Reference: executionctx.SessionID(calling).String()})
		if err != nil {
			return codemode.Outcome{}, err
		}
		calling, err = framecall.WithInvocation(calling, invocation)
		if err != nil {
			return codemode.Outcome{}, err
		}
		var outcome codemode.Outcome
		err = borrowed.Call(calling, binding.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
			var err error
			outcome, err = run.Query(ctx, service, input)
			return err
		}, tools)
		return outcome, err
	}
}
