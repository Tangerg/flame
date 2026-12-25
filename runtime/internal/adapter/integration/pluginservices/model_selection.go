package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/google/uuid"
)

func (o *CallComposition) SelectModel(ctx context.Context, proposal models.SelectionInput) (flamemodel.Selection, error) {
	if proposal.Request == nil {
		return flamemodel.Selection{}, errors.New("model selection: the request to route is required")
	}
	if err := proposal.Proposed.ValidateExact(); err != nil {
		return flamemodel.Selection{}, err
	}
	contract, err := pluginsdk.ModelSelectionContract()
	if err != nil {
		return flamemodel.Selection{}, err
	}
	binding, chosen, err := o.selectedModelRoute(ctx, contract)
	if err != nil {
		return flamemodel.Selection{}, err
	}
	if !chosen {
		return proposal.Proposed, nil
	}
	live, err := o.calls.resolveContribution(ctx, plugins.CallRequest{Installation: binding.InstallationID(), Digest: binding.Digest, Contribution: binding.ContributionID, Contract: contract})
	if err != nil {
		return flamemodel.Selection{}, err
	}
	if !live.SameContribution(binding) {
		return flamemodel.Selection{}, plugin.ErrStale
	}
	ctx, err = framecall.WithInvocation(ctx, derivedInvocation(ctx))
	if err != nil {
		return flamemodel.Selection{}, err
	}
	method, err := pluginsdk.ModelSelectionMethod()
	if err != nil {
		return flamemodel.Selection{}, err
	}
	input := pluginsdk.ModelSelectionRequest{
		Use: proposal.Use,
		Proposed: pluginsdk.ModelSelection{
			Provider: proposal.Proposed.Provider(), Model: proposal.Proposed.Model(), ReasoningEffort: proposal.Proposed.ReasoningEffort(),
		},
		Request: *proposal.Request.Clone(),
	}
	if err := input.Validate(); err != nil {
		return flamemodel.Selection{}, err
	}
	result, err := callContribution(ctx, o.calls.backends, binding, method, input)
	if err != nil {
		return flamemodel.Selection{}, err
	}
	if err := result.Validate(); err != nil {
		return flamemodel.Selection{}, err
	}
	selected, err := flamemodel.NewWithReasoningEffort(result.Provider, result.Model, result.ReasoningEffort)
	if err != nil {
		return flamemodel.Selection{}, errors.Join(err, errors.New("model selection: selected route is invalid"))
	}
	return selected, nil
}

func (o *CallComposition) selectedModelRoute(ctx context.Context, contract *plugincontract.Capability) (plugins.ContributionBinding, bool, error) {
	var binding plugins.ContributionBinding
	chosen := false
	err := o.admission.Admit(ctx, func(ctx context.Context) error {
		choice, found, err := o.calls.selections.Get(ctx, contract.Config().Reference)
		if err != nil || !found || !choice.Snapshot().Selected() {
			return err
		}
		binding, chosen, err = plugins.SelectedContribution(ctx, o.calls.framework, o.calls.installations, o.calls.selections, contract)
		if err == nil && !chosen {
			err = plugin.ErrUnavailable
		}
		return err
	})
	return binding, chosen, err
}

// derivedInvocation identifies a call Runtime makes on behalf of whatever ctx
// is already doing.
func derivedInvocation(ctx context.Context) framecall.Invocation {
	id := uuid.NewString()
	target := framecall.Target{Scope: extension.ScopeCall, Reference: id}
	invocation := framecall.Invocation{ID: id, Origin: extension.Automatic, Parent: operation.Identity(ctx), Target: target}
	if parent, err := operation.Capture(ctx, target); err == nil {
		invocation.Origin, invocation.Parent = parent.Origin, parent.ID
	}
	if parent, found := framecall.InvocationFrom(ctx); found {
		invocation.Origin, invocation.Parent = parent.Origin, parent.ID
	}
	return invocation
}
