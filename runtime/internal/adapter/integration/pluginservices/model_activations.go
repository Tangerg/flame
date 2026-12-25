package pluginservices

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func (o *CallComposition) Activations(ctx context.Context, bindings []plugins.ContributionBinding) ([]plugin.Activation, error) {
	activations, err := o.resolveActivations(ctx, bindings)
	if err != nil {
		return nil, err
	}
	if err := o.admission.Admit(ctx, func(ctx context.Context) error {
		return o.validateActivationsUnder(ctx, activations)
	}); err != nil {
		return nil, err
	}
	return activations, nil
}

func (o *CallComposition) resolveActivations(ctx context.Context, bindings []plugins.ContributionBinding) ([]plugin.Activation, error) {
	var activations []plugin.Activation
	for _, binding := range bindings {
		activation := binding.Activation
		if !activation.Valid() {
			// Starting a backend enters Frame admission. Recheck the selected
			// activation under that boundary once startup is complete.
			var err error
			activation, err = o.calls.backends.Activation(ctx, binding.ServerID())
			if err != nil {
				return nil, err
			}
		}
		original, err := plugins.OriginalActivation([]plugin.Activation{activation}, binding.ServerID(), binding.Digest)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(activations, original.Equal) {
			activations = append(activations, original)
		}
	}
	return activations, nil
}

func (o *CallComposition) validateActivationsUnder(ctx context.Context, activations []plugin.Activation) error {
	for _, activation := range activations {
		if err := o.calls.framework.ValidateBindingUnder(ctx, activation.Binding()); err != nil {
			return plugins.FrameworkError(err)
		}
	}
	return nil
}

// admitCaptured requires that every captured contribution is still the one its
// installation serves under the contract.
func (o *CallComposition) admitCaptured(ctx context.Context, contract *plugincontract.Capability, bindings ...plugins.ContributionBinding) error {
	for _, binding := range bindings {
		current, err := o.calls.resolveContribution(ctx, plugins.CallRequest{Installation: binding.InstallationID(), Digest: binding.Digest, Contribution: binding.ContributionID, Contract: contract})
		if err != nil {
			return err
		}
		if !current.SameContribution(binding) {
			return plugin.ErrStale
		}
	}
	return nil
}

func (o *CallComposition) Pending(bindings []plugins.ContributionBinding) bool {
	for _, status := range o.calls.backends.Statuses() {
		if status.State == mcpserver.ConnectionConnecting && slices.ContainsFunc(bindings, func(binding plugins.ContributionBinding) bool { return binding.ServerID() == status.Server }) {
			return true
		}
	}
	return false
}
