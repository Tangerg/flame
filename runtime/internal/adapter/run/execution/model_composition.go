package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	flameidentity "github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

type interactionCallComposition interface {
	Resolve(context.Context) ([]plugins.ContributionBinding, error)
	ResolveInput(context.Context) ([]plugins.ContributionBinding, error)
	ResolveToolProposals(context.Context) ([]plugins.ContributionBinding, error)
	Reach(context.Context, []plugins.ContributionBinding) error
	Pending([]plugin.Dependency) error
	Bind(chat.Model, chat.Streamer, []plugins.ContributionBinding) (chat.Model, chat.Streamer)
	PrepareInput(context.Context, []plugins.ContributionBinding, flamemodel.Selection, *chat.Request) (*chat.Request, error)
	PrepareToolProposal(context.Context, []plugins.ContributionBinding, chat.ToolCall) (chat.ToolCall, error)
	HeldDependencies() []plugin.Dependency
}

// interactionComposition is what the model calls and the proposed Tool calls of
// one execution pass through.
type interactionComposition struct {
	observers []plugins.ContributionBinding
	inputs    []plugins.ContributionBinding
	proposals []plugins.ContributionBinding
}

func (c interactionComposition) bindings() []plugins.ContributionBinding {
	return slices.Concat(c.observers, c.inputs, c.proposals)
}

// reachComposition returns the composition of a new execution, or the one that
// a checkpoint kept, while every plugin in it runs.
func (i *InteractionExecutor) reachComposition(ctx context.Context, checkpoint *interactionCheckpointState) (interactionComposition, error) {
	composition, err := i.selectedComposition(ctx, checkpoint)
	if err != nil {
		return interactionComposition{}, err
	}
	return composition, i.config.CallComposition.Reach(ctx, composition.bindings())
}

func (i *InteractionExecutor) selectedComposition(ctx context.Context, checkpoint *interactionCheckpointState) (interactionComposition, error) {
	if checkpoint != nil {
		return checkpoint.composition, nil
	}
	observers, err := i.config.CallComposition.Resolve(ctx)
	if err != nil {
		return interactionComposition{}, err
	}
	inputs, err := i.config.CallComposition.ResolveInput(ctx)
	if err != nil {
		return interactionComposition{}, err
	}
	proposals, err := i.config.CallComposition.ResolveToolProposals(ctx)
	return interactionComposition{observers: observers, inputs: inputs, proposals: proposals}, err
}

// An absent list is not an empty one: the checkpoint cannot prove which
// contributions it observed.
type interactionCompositionWire struct {
	ModelObservers *[]contributionBindingWire `json:"modelObservers"`
	ModelInputs    *[]contributionBindingWire `json:"modelInputs"`
	ToolProposals  *[]contributionBindingWire `json:"toolProposals"`
}

func (c interactionComposition) wire() interactionCompositionWire {
	return interactionCompositionWire{
		ModelObservers: new(contributionBindingsWire(c.observers)),
		ModelInputs:    new(contributionBindingsWire(c.inputs)),
		ToolProposals:  new(contributionBindingsWire(c.proposals)),
	}
}

func (w interactionCompositionWire) restore() (interactionComposition, error) {
	observers, err := decodeFrozenBindings("model observer", w.ModelObservers, pluginsdk.ModelObserverContract)
	if err != nil {
		return interactionComposition{}, err
	}
	inputs, err := decodeFrozenBindings("model input", w.ModelInputs, pluginsdk.ModelInputContract)
	if err != nil {
		return interactionComposition{}, err
	}
	proposals, err := decodeFrozenBindings("Tool proposal", w.ToolProposals, pluginsdk.ToolProposalContract)
	return interactionComposition{observers: observers, inputs: inputs, proposals: proposals}, err
}

func decodeFrozenBindings(name string, frozen *[]contributionBindingWire, contract func() (*plugincontract.Capability, error)) ([]plugins.ContributionBinding, error) {
	if frozen == nil {
		return nil, fmt.Errorf("execution: checkpoint %s bindings are required", name)
	}
	capability, err := contract()
	if err != nil {
		return nil, err
	}
	return decodeContributionBindings(*frozen, capability.Identity())
}

type contributionBindingWire struct {
	Installation   flameidentity.InstallationID `json:"installation"`
	Digest         framevalue.Digest            `json:"digest"`
	Contribution   plugin.ContributionID        `json:"contribution"`
	ContractDigest framevalue.Digest            `json:"contractDigest"`
}

func frozenContribution(binding plugins.ContributionBinding) contributionBindingWire {
	return contributionBindingWire{
		Installation: binding.InstallationID, Digest: binding.Digest,
		Contribution: binding.ContributionID, ContractDigest: binding.Contract.Digest(),
	}
}

func contributionBindingsWire(bindings []plugins.ContributionBinding) []contributionBindingWire {
	values := make([]contributionBindingWire, len(bindings))
	for index, binding := range bindings {
		values[index] = frozenContribution(binding)
	}
	return values
}

func (w contributionBindingWire) binding(contract framevalue.JSON) (plugins.ContributionBinding, error) {
	if w.ContractDigest != contract.Digest() {
		return plugins.ContributionBinding{}, errors.New("execution: model contribution contract changed")
	}
	binding := plugins.ContributionBinding{InstallationID: w.Installation, Digest: w.Digest, ContributionID: w.Contribution, Contract: contract}
	return binding, errors.Join(binding.Dependency().Validate(), w.Contribution.Validate())
}

func decodeContributionBindings(values []contributionBindingWire, contract framevalue.JSON) ([]plugins.ContributionBinding, error) {
	bindings := make([]plugins.ContributionBinding, len(values))
	seen := make(map[extension.ContributionSource]bool, len(values))
	for index, value := range values {
		binding, err := value.binding(contract)
		if err != nil {
			return nil, err
		}
		member := binding.ContributionSource()
		if seen[member] {
			return nil, errors.New("execution: duplicate model contribution binding")
		}
		seen[member] = true
		bindings[index] = binding
	}
	return bindings, nil
}
