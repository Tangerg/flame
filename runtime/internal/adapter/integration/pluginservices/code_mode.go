package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// ResolveScriptTool offers the engine that a person chose, unless it cannot
// run. A source names the one that a waiting Run was given instead.
func (c *CommandCalls) ResolveScriptTool(ctx context.Context, source extension.ContributionSource) (toolset.ScriptTool, error) {
	contract, err := codemode.Contract()
	if err != nil {
		return toolset.ScriptTool{}, err
	}
	var engine plugin.ContributionSource
	if source == (extension.ContributionSource{}) {
		engine, err = c.required(ctx, contract)
		if err == nil {
			err = reach(ctx, c.backends, engine)
		}
		if errors.Is(err, plugin.ErrUnavailable) {
			return toolset.ScriptTool{}, nil
		}
	} else {
		engine, err = plugins.CapturedContribution(ctx, c.framework, c.installations, contract, source)
	}
	if err != nil {
		return toolset.ScriptTool{}, err
	}
	tool, err := toolset.NewScriptTool(c.useScriptEngine(engine))
	if err != nil {
		return toolset.ScriptTool{}, err
	}
	return toolset.ScriptTool{Tool: tool, Engine: engine}, nil
}

func (c *CommandCalls) useScriptEngine(engine plugin.ContributionSource) toolset.ScriptRunner {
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
		calling, err := enterContributionPhase(ctx, engine)
		if err != nil {
			return codemode.Outcome{}, err
		}
		borrowed, err := borrowContribution(calling, c.backends, engine)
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
		return backendadapter.Invoke(calling, borrowed, engine.Contribution, run, input, tools)
	}
}
