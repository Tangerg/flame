package pluginservices

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	adapterhooks "github.com/Tangerg/flame/runtime/internal/adapter/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/google/uuid"
)

func (c *CommandCalls) AcquireHooks(ctx context.Context) (adapterhooks.Use, error) {
	contract, err := hookprovider.Contract()
	if err != nil {
		return nil, err
	}
	binding, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
	if err != nil || !found {
		return nil, err
	}
	activation, err := c.backends.Activation(ctx, binding.ServerID())
	if err != nil {
		return nil, err
	}
	activation, err = plugins.OriginalActivation([]plugin.Activation{activation}, binding.ServerID(), binding.Digest)
	if err != nil {
		return nil, err
	}
	binding.Activation = activation
	borrowed, err := borrowContribution(ctx, c.backends, binding)
	if err != nil {
		return nil, err
	}
	return &hookUse{calls: c, binding: binding, session: borrowed, captureID: uuid.NewString()}, nil
}

type hookUse struct {
	calls     *CommandCalls
	binding   plugins.ContributionBinding
	session   *backend.Lease
	captureID string
}

func (u *hookUse) Provider() plugin.BindingChoice { return u.binding.Choice() }

func (u *hookUse) Discover(ctx context.Context, input hookprovider.Discovery) ([]hook.Hook, error) {
	method, err := hookprovider.DiscoverMethod()
	if err != nil {
		return nil, err
	}
	rules, err := query(ctx, u.binding, u.session, method, input)
	if refusal, ok := frame.RefusalOf(err); ok && refusal.Code == hookprovider.InvalidConfigurationCode {
		return nil, &hooks.ConfigurationError{Reason: refusal.Message}
	}
	return rules, err
}

func (u *hookUse) Evaluate(ctx context.Context, request hookprovider.Evaluation) (hookprovider.Advice, error) {
	method, err := hookprovider.EvaluateMethod()
	if err != nil {
		return hookprovider.Advice{}, err
	}
	calling := ctx
	if operation.Identity(calling) == "" {
		if caller, found := framecall.InvocationFrom(calling); found {
			calling = operation.Adopt(calling, caller.ID, caller.Origin, caller.Parent)
		} else {
			calling = operation.Start(calling, extension.Automatic, "hooks.capture", u.captureID)
		}
	}
	calling = operation.Bind(calling, "hooks.evaluate", operation.Identity(calling)+":"+string(request.Input.Event))
	reply, err := invokeResolvedCommand[hookprovider.Evaluation, hookprovider.Advice](calling, u.calls, method.Method().Name(), request, hookprovider.Advice.Validate, func(context.Context) (plugins.ContributionBinding, error) { return u.binding, nil })
	return reply.value, err
}

func (u *hookUse) Close() error { return u.session.Close() }
