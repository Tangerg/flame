package pluginservices

import (
	"context"
	"errors"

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

func (c *CommandCalls) HookProvider(ctx context.Context) (adapterhooks.Provider, bool, error) {
	contract, err := hookprovider.Contract()
	if err != nil {
		return nil, false, err
	}
	binding, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
	if err != nil || !found {
		return nil, false, err
	}
	return &chosenHooks{calls: c, binding: binding, captureID: uuid.NewString()}, true, nil
}

// chosenHooks keeps the release that a person chose when the event began, so the
// provider that finds the rules also evaluates them.
type chosenHooks struct {
	calls     *CommandCalls
	binding   plugins.ContributionBinding
	captureID string
}

func (h *chosenHooks) Choice() plugin.BindingChoice { return h.binding.Choice() }

func (h *chosenHooks) Discover(ctx context.Context, input hookprovider.Discovery) (_ []hook.Hook, returned error) {
	method, err := hookprovider.DiscoverMethod()
	if err != nil {
		return nil, err
	}
	lease, err := borrowContribution(ctx, h.calls.backends, h.binding)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	rules, err := query(ctx, h.binding, lease, method, input)
	if refusal, ok := frame.RefusalOf(err); ok && refusal.Code == hookprovider.InvalidConfigurationCode {
		return nil, &hooks.ConfigurationError{Reason: refusal.Message}
	}
	return rules, err
}

func (h *chosenHooks) Evaluate(ctx context.Context, request hookprovider.Evaluation) (hookprovider.Advice, error) {
	method, err := hookprovider.EvaluateMethod()
	if err != nil {
		return hookprovider.Advice{}, err
	}
	calling := ctx
	if operation.Identity(calling) == "" {
		if caller, found := framecall.InvocationFrom(calling); found {
			calling = operation.Adopt(calling, caller.ID, caller.Origin, caller.Parent)
		} else {
			calling = operation.Start(calling, extension.Automatic, "hooks.capture", h.captureID)
		}
	}
	calling = operation.Bind(calling, "hooks.evaluate", operation.Identity(calling)+":"+string(request.Input.Event))
	advice, err := invokeResolvedCommand(calling, h.calls, method, request, boundTo(h.binding))
	if err != nil {
		return hookprovider.Advice{}, err
	}
	return advice, advice.Validate()
}
