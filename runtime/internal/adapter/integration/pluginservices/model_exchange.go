package pluginservices

import (
	"context"
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
)

// heldExchange is what one independent exchange runs with. Its releases stay
// installed until the exchange ends.
type heldExchange struct {
	observers   []plugins.ContributionBinding
	inputs      []plugins.ContributionBinding
	activations []plugin.Activation
}

// exchange performs one model call that belongs to no conversation, with the
// input transforms and observers installed now.
func (o *CallComposition) exchange(ctx context.Context, selected modeladapter.SelectedChat, request *chat.Request) (response *chat.Response, returned error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, errInvocationRequired
	}
	ctx, finish, err := executionctx.StartIndependentModelCall(ctx, invocation.ID, selected.Selection())
	if err != nil {
		return nil, err
	}
	outcome := errors.New("model exchange: the call did not return normally")
	defer func() { returned = errors.Join(returned, finish(ctx, outcome)) }()
	response, outcome = o.perform(ctx, selected, request)
	return response, outcome
}

func (o *CallComposition) perform(ctx context.Context, selected modeladapter.SelectedChat, request *chat.Request) (*chat.Response, error) {
	held, err := o.hold(ctx, selected)
	if err != nil {
		return nil, err
	}
	defer o.letGo(held)
	sent, err := selected.PrepareRequest(request)
	if err != nil {
		return nil, err
	}
	sent, err = o.PrepareInput(ctx, held.inputs, selected.Selection(), sent)
	if err != nil {
		return nil, err
	}
	if err := selected.AdmitRequest(ctx, sent); err != nil {
		return nil, err
	}
	model, _ := o.Bind(selected.Model(), nil, held.observers)
	return model.Call(ctx, sent)
}

func (o *CallComposition) hold(ctx context.Context, selected modeladapter.SelectedChat) (*heldExchange, error) {
	observers, err := o.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	inputs, err := o.ResolveInput(ctx)
	if err != nil {
		return nil, err
	}
	bindings := slices.Concat(observers, inputs)
	if capture, found := selected.Capture(); found {
		bindings = append(bindings, capture.Binding)
	}
	activations, err := o.resolveActivations(ctx, bindings)
	if err != nil {
		return nil, err
	}
	held := &heldExchange{activations: activations}
	if err := o.admission.Admit(ctx, func(ctx context.Context) error {
		if err := o.validateActivationsUnder(ctx, activations); err != nil {
			return err
		}
		held.observers, err = plugins.BindActivations(observers, activations)
		if err != nil {
			return err
		}
		held.inputs, err = plugins.BindActivations(inputs, activations)
		if err != nil {
			return err
		}
		o.mu.Lock()
		o.held[held] = struct{}{}
		o.mu.Unlock()
		return nil
	}); err != nil {
		return nil, err
	}
	return held, nil
}

func (o *CallComposition) letGo(held *heldExchange) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.held, held)
}

// HeldDependencies are the releases that running exchanges still need.
func (o *CallComposition) HeldDependencies() []plugin.Dependency {
	o.mu.Lock()
	defer o.mu.Unlock()
	var values []plugin.Dependency
	for held := range o.held {
		for _, activation := range held.activations {
			values = append(values, activation.Dependencies()...)
		}
	}
	return plugin.CompactDependencies(values)
}
