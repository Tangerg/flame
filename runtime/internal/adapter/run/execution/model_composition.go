package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	"github.com/Tangerg/scope/core/chat"
)

type interactionCallComposition interface {
	Resolve(context.Context) ([]plugin.ContributionSource, error)
	ResolveInput(context.Context) ([]plugin.ContributionSource, error)
	ResolveToolProposals(context.Context) ([]plugin.ContributionSource, error)
	Reach(context.Context, []plugin.ContributionSource) error
	Pending([]plugin.Dependency) error
	Bind(chat.Model, chat.Streamer, []plugin.ContributionSource) (chat.Model, chat.Streamer)
	PrepareInput(context.Context, []plugin.ContributionSource, flamemodel.Selection, *chat.Request) (*chat.Request, error)
	PrepareToolProposal(context.Context, []plugin.ContributionSource, chat.ToolCall) (chat.ToolCall, error)
	HeldDependencies() []plugin.Dependency
}

// interactionComposition is what the model calls and the proposed Tool calls of
// one execution pass through.
type interactionComposition struct {
	Observers []plugin.ContributionSource `json:"modelObservers"`
	Inputs    []plugin.ContributionSource `json:"modelInputs"`
	Proposals []plugin.ContributionSource `json:"toolProposals"`
}

func (c interactionComposition) sources() []plugin.ContributionSource {
	return slices.Concat(c.Observers, c.Inputs, c.Proposals)
}

func (c interactionComposition) validate() error {
	return errors.Join(
		validateLayers("model observer", c.Observers, pluginsdk.ModelObserverContract),
		validateLayers("model input", c.Inputs, pluginsdk.ModelInputContract),
		validateLayers("Tool proposal", c.Proposals, pluginsdk.ToolProposalContract),
	)
}

func validateLayers(name string, sources []plugin.ContributionSource, contract func() (*plugincontract.Capability, error)) error {
	capability, err := contract()
	if err != nil {
		return err
	}
	for index, source := range sources {
		if err := source.Validate(); err != nil {
			return fmt.Errorf("execution: %s: %w", name, err)
		}
		if source.ContractDigest != capability.Identity().Digest() {
			return fmt.Errorf("execution: %s %s has another contract", name, source.Contribution)
		}
		if slices.Contains(sources[:index], source) {
			return fmt.Errorf("execution: %s %s is repeated", name, source.Contribution)
		}
	}
	return nil
}

// reachComposition returns the composition of a new execution, or the one that
// a checkpoint kept, while every plugin in it runs.
func (i *InteractionExecutor) reachComposition(ctx context.Context, checkpoint *interactionCheckpointState) (interactionComposition, error) {
	composition, err := i.selectedComposition(ctx, checkpoint)
	if err != nil {
		return interactionComposition{}, err
	}
	return composition, i.config.CallComposition.Reach(ctx, composition.sources())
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
	return interactionComposition{Observers: observers, Inputs: inputs, Proposals: proposals}, err
}
