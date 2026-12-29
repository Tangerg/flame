package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	"golang.org/x/sync/errgroup"
)

// ContributeRunContext asks every enabled contributor at the same time. One that
// cannot answer keeps the Run from starting, because only the plugin knows
// whether the model may work without its text.
func (c *CommandCalls) ContributeRunContext(ctx context.Context, scope runs.ExecutionScope, message string) ([]execution.PluginContext, error) {
	contract, err := pluginsdk.RunContextContract()
	if err != nil {
		return nil, err
	}
	method, err := pluginsdk.RunContextMethod()
	if err != nil {
		return nil, err
	}
	contributors, err := plugins.EnabledContributions(ctx, c.installations, contract)
	if err != nil {
		return nil, err
	}
	contributed := make([]execution.PluginContext, len(contributors))
	asking, asked := errgroup.WithContext(executionctx.WithRunScope(ctx, scope, run.Capabilities{}))
	for index, contributor := range contributors {
		asking.Go(func() error {
			text, err := c.askContributor(asked, contributor, method, message)
			contributed[index] = text
			if ended := frame.ContextError(asked); err != nil && ended != nil {
				return ended
			}
			return err
		})
	}
	if err := asking.Wait(); err != nil {
		return nil, err
	}
	return contributed, nil
}

func (c *CommandCalls) askContributor(ctx context.Context, contributor plugin.ContributionSource, method frame.TypedMethod[pluginsdk.RunContextRequest, pluginsdk.RunContext], message string) (_ execution.PluginContext, returned error) {
	contributor, lease, err := c.backends.BorrowContribution(ctx, contributor)
	if err != nil {
		return execution.PluginContext{}, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	target, err := backendadapter.Execution(executionctx.Scope(ctx))
	if err != nil {
		return execution.PluginContext{}, err
	}
	request := pluginsdk.RunContextRequest{Execution: target, Message: message}
	text, err := query(ctx, contributor, lease, method, request)
	if err != nil {
		return execution.PluginContext{}, &runs.PluginContextError{Plugin: lease.Title(), Err: err}
	}
	return execution.PluginContext{Plugin: lease.Name(), RunContext: text}, nil
}
