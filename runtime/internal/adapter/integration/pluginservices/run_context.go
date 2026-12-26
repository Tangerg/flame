package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	"golang.org/x/sync/errgroup"
)

// ContributeRunContext asks every enabled contributor at the same time. One that
// cannot answer keeps the Run from starting, because only the plugin knows
// whether the model may work without its text.
func (c *CommandCalls) ContributeRunContext(ctx context.Context, started session.Session, message string) ([]execution.PluginContext, error) {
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
	request := pluginsdk.RunContextRequest{
		SessionID: started.ID().String(), Workspace: started.Workspace().Path(), Project: started.Project().String(), Message: message,
	}
	contributed := make([]execution.PluginContext, len(contributors))
	asking, asked := errgroup.WithContext(executionctx.WithSessionScope(ctx, started.ID(), request.Workspace))
	for index, contributor := range contributors {
		asking.Go(func() error {
			text, err := c.askContributor(asked, contributor, method, request)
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

func (c *CommandCalls) askContributor(ctx context.Context, contributor plugin.ContributionSource, method frame.TypedMethod[pluginsdk.RunContextRequest, pluginsdk.RunContext], request pluginsdk.RunContextRequest) (_ execution.PluginContext, returned error) {
	contributor, lease, err := c.backends.BorrowContribution(ctx, contributor)
	if err != nil {
		return execution.PluginContext{}, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	text, err := query(ctx, contributor, lease, method, request)
	if err != nil {
		return execution.PluginContext{}, &runs.PluginContextError{Plugin: lease.Title(), Err: err}
	}
	return execution.PluginContext{Plugin: lease.Name(), RunContext: text}, nil
}
