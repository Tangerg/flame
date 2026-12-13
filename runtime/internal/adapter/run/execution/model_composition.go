package execution

import (
	"context"
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	flameidentity "github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

type interactionCallComposition interface {
	Pending([]plugins.ContributionBinding) bool
	RestorationFailure([]plugins.ContributionBinding) (bool, error)
	ResolveToolProposals(context.Context) ([]plugins.ContributionBinding, error)
	ValidateToolProposals(context.Context, []plugins.ContributionBinding) error
	PrepareToolProposal(context.Context, []plugins.ContributionBinding, chat.ToolCall) (chat.ToolCall, error)
	Activations(context.Context, []plugins.ContributionBinding) ([]plugin.Activation, error)
	ResolveInput(context.Context) ([]plugins.ContributionBinding, error)
	ValidateInput(context.Context, []plugins.ContributionBinding) error
	PrepareInput(context.Context, []plugins.ContributionBinding, flamemodel.Selection, *chat.Request) (*chat.Request, error)
	ResolveContext(context.Context) ([]plugins.ContributionBinding, error)
	ValidateContext(context.Context, []plugins.ContributionBinding) error
	PrepareContext(context.Context, []plugins.ContributionBinding, flamemodel.Selection, flamemodel.Use, *chat.Request, *chat.Message, []chat.Message) ([]chat.Message, error)
	Resolve(context.Context) ([]plugins.ContributionBinding, error)
	Validate(context.Context, []plugins.ContributionBinding) error
	HeldDependencies() []plugin.Dependency
	Bind(chat.Model, chat.Streamer, []plugins.ContributionBinding) (chat.Model, chat.Streamer)
}

func (i *interactionSession) compositionBindings() []plugins.ContributionBinding {
	bindings := append([]plugins.ContributionBinding{}, i.modelObservers...)
	bindings = append(bindings, i.modelContexts...)
	bindings = append(bindings, i.modelInputs...)
	bindings = append(bindings, i.toolProposals...)
	if capture, found := i.selectedChat.Capture(); found {
		bindings = append(bindings, capture.Binding)
	}
	return bindings
}

type contributionBindingWire struct {
	Installation   string            `json:"installation"`
	Digest         framevalue.Digest `json:"digest"`
	Contribution   string            `json:"contribution"`
	Server         string            `json:"server"`
	ContractDigest framevalue.Digest `json:"contractDigest"`
}

func frozenContribution(binding plugins.ContributionBinding) contributionBindingWire {
	return contributionBindingWire{
		Installation: binding.InstallationID.String(), Digest: binding.Digest,
		Contribution: binding.ContributionID.String(), Server: binding.ServerName.String(),
		ContractDigest: binding.Contract.Digest(),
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
	if w.ContractDigest.IsZero() || w.ContractDigest != contract.Digest() {
		return plugins.ContributionBinding{}, errors.New("execution: model contribution contract changed")
	}
	if err := w.Digest.Validate(); err != nil {
		return plugins.ContributionBinding{}, err
	}
	installation, err := flameidentity.ParseInstallation(w.Installation)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	contribution, err := plugin.ParseContributionID(w.Contribution)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	server, err := mcpserver.ParseServerName(w.Server)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	origin, err := mcpserver.InstallationOrigin(installation)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	id, err := mcpserver.NewID(origin, server)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	return plugins.ContributionBinding{
		InstallationID: installation, Digest: w.Digest, ContributionID: contribution,
		ServerName: server, ServerID: id, Contract: contract,
	}, nil
}

func decodeContributionBindings(values []contributionBindingWire, contract framevalue.JSON) ([]plugins.ContributionBinding, error) {
	bindings := make([]plugins.ContributionBinding, len(values))
	seen := make(map[plugin.CompositionMember]bool, len(values))
	for index, value := range values {
		binding, err := value.binding(contract)
		if err != nil {
			return nil, err
		}
		member := plugin.CompositionMember{Installation: binding.InstallationID, Contribution: binding.ContributionID}
		if seen[member] {
			return nil, errors.New("execution: duplicate model contribution binding")
		}
		seen[member] = true
		bindings[index] = binding
	}
	return bindings, nil
}

func activationIdentities(activations []plugin.Activation) []string {
	identities := make([]string, len(activations))
	for i, activation := range activations {
		identities[i] = activation.Identity().String()
	}
	return identities
}

func (i *interactionSession) bindCompositionActivations(activations []plugin.Activation) error {
	var err error
	i.modelObservers, err = plugins.BindActivations(i.modelObservers, activations)
	if err != nil {
		return err
	}
	i.modelContexts, err = plugins.BindActivations(i.modelContexts, activations)
	if err != nil {
		return err
	}
	i.modelInputs, err = plugins.BindActivations(i.modelInputs, activations)
	if err != nil {
		return err
	}
	i.toolProposals, err = plugins.BindActivations(i.toolProposals, activations)
	if err != nil {
		return err
	}
	var selected []plugin.Activation
	for _, binding := range i.compositionBindings() {
		if !slices.ContainsFunc(selected, binding.Activation.Equal) {
			selected = append(selected, binding.Activation)
		}
	}
	i.state.mu.Lock()
	i.compositionActivations = selected
	i.state.mu.Unlock()
	return nil
}
