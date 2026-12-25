package plugins

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

type Collaborator struct {
	Optional bool
	ID       plugin.ContributionID
	Bindings []ContributionBinding
}

type requirementCatalog struct {
	installations map[identity.InstallationID]plugin.Snapshot
	selections    map[string]plugin.SelectionRecord
	compositions  map[string]plugin.OrderedComposition
}

type Requirements struct {
	Ready bool
	Slots []Collaborator
}

func (b *Bindings) ResolveRequirements(ctx context.Context, owner plugin.ContributionSource) (Requirements, error) {
	catalog, err := readRequirementCatalog(ctx, b.installations, b.selections, b.store)
	if err != nil {
		return Requirements{}, err
	}
	root, found := catalog.installations[owner.Installation]
	if !found {
		return Requirements{}, plugin.ErrStale
	}
	declared, err := owner.Active(root)
	if err != nil {
		return Requirements{}, err
	}
	_, err = catalog.graph(root, declared.Server)
	if err != nil && !errors.Is(err, ErrDependencyMissing) {
		return Requirements{}, err
	}
	result := Requirements{Ready: err == nil}
	for _, required := range declared.Requires {
		bindings, err := catalog.candidates(required)
		if err != nil {
			return Requirements{}, err
		}
		result.Slots = append(result.Slots, Collaborator{ID: required.ID, Optional: required.Optional, Bindings: bindings})
	}
	return result, nil
}

func readRequirementCatalog(ctx context.Context, store Store, selections SelectionStore, compositions CompositionStore) (requirementCatalog, error) {
	var snapshots []plugin.Snapshot
	var choices []plugin.ProviderSelection
	var ordered []plugin.OrderedComposition
	err := store.ReadSnapshot(ctx, func(tx context.Context) error {
		var err error
		if snapshots, err = store.List(tx); err != nil {
			return err
		}
		if choices, err = selections.List(tx); err != nil {
			return err
		}
		ordered, err = compositions.List(tx)
		return err
	})
	if err != nil {
		return requirementCatalog{}, err
	}
	catalog := requirementCatalog{
		installations: make(map[identity.InstallationID]plugin.Snapshot, len(snapshots)),
		selections:    make(map[string]plugin.SelectionRecord, len(choices)),
		compositions:  make(map[string]plugin.OrderedComposition, len(ordered)),
	}
	for _, snapshot := range snapshots {
		catalog.installations[snapshot.Installation.ID()] = snapshot
	}
	for _, choice := range choices {
		record := choice.Snapshot()
		catalog.selections[record.Role] = record
	}
	for _, composition := range ordered {
		catalog.compositions[composition.ContractReference()] = composition
	}
	return catalog, nil
}

// providers are the implementations that a backend starts with. A requirement
// that is not optional needs one.
func (c requirementCatalog) providers(required plugin.Requirement) ([]ContributionBinding, error) {
	candidates, err := c.candidates(required)
	if err != nil || len(candidates) != 0 || required.Optional {
		return candidates, err
	}
	contract, err := plugincontract.ParseCapability(required.Contract.Bytes())
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%w: %w", ErrDependencyMissing, plugin.Unselected.Require(contract.Config().Reference))
}

func (c requirementCatalog) candidates(required plugin.Requirement) ([]ContributionBinding, error) {
	contract, err := plugincontract.ParseCapability(required.Contract.Bytes())
	if err != nil {
		return nil, err
	}
	config := contract.Config()
	if config.Composition == plugincontract.Decoration {
		return c.decorators(required, contract)
	}
	if config.Composition == plugincontract.Collection {
		return enabledContributions(maps.Values(c.installations), contract, nil)
	}
	choice, found := c.selections[config.Reference]
	if !found {
		return nil, nil
	}
	return enabledContributions(maps.Values(c.installations), contract, choice.Matches)
}

func (c requirementCatalog) decorators(required plugin.Requirement, contract *plugincontract.Capability) ([]ContributionBinding, error) {
	composition, found := c.compositions[contract.Config().Reference]
	if !found {
		return nil, nil
	}
	if members := composition.Members(); len(members) != 0 && members[0].ContractDigest != contract.Identity().Digest() {
		return nil, fmt.Errorf("%w: dependency %s composition contract differs", plugin.ErrUnavailable, required.ID)
	}
	return resolveCompositionMembers(composition, func(id identity.InstallationID) (plugin.Snapshot, bool, error) {
		snapshot, found := c.installations[id]
		return snapshot, found, nil
	})
}
