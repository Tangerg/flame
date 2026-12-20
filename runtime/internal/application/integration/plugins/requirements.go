package plugins

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/sdk/go/host"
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

func (b *Bindings) ResolveRequirements(ctx context.Context, owner ContributionSource) (Requirements, error) {
	var catalog requirementCatalog
	err := b.readSnapshot(ctx, func(tx context.Context) error {
		var err error
		catalog, err = readRequirementCatalog(tx, b.installations, b.selections, b.store)
		return err
	})
	if err != nil {
		return Requirements{}, err
	}
	root, found := catalog.installations[owner.Installation]
	if !found {
		return Requirements{}, plugin.ErrStale
	}
	declared, _, err := owner.match(root.Selected)
	if err != nil {
		return Requirements{}, err
	}
	if !root.Installation.ServerEnabled(declared.Server) {
		return Requirements{}, plugin.ErrDisabled
	}
	plan, err := catalog.plan(ctx, b.host, root, declared.Server)
	if errors.Is(err, errMissingRequirement) {
		// An incomplete graph has no Frame capture. Report only the
		// declared slots in this same read, without granting a binding.
		result := Requirements{}
		for _, required := range declared.Requires {
			bindings, err := catalog.candidates(required)
			if err != nil {
				return Requirements{}, err
			}
			result.Slots = append(result.Slots, Collaborator{ID: required.ID, Optional: required.Optional, Bindings: bindings})
		}
		return result, nil
	}
	if err != nil {
		return Requirements{}, err
	}
	binding, err := plan.Snapshot()
	if err != nil {
		return Requirements{}, err
	}
	slots, err := catalog.collaborators(root, declared, binding)
	if err != nil {
		return Requirements{}, err
	}
	return Requirements{Ready: true, Slots: slots}, nil
}

func readRequirementCatalog(ctx context.Context, store Store, selections SelectionStore, compositions CompositionStore) (requirementCatalog, error) {
	snapshots, err := store.List(ctx)
	if err != nil {
		return requirementCatalog{}, err
	}
	choices, err := selections.List(ctx)
	if err != nil {
		return requirementCatalog{}, err
	}
	ordered, err := compositions.List(ctx)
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

func compareBindings(a, b ContributionBinding) int {
	return cmp.Or(
		strings.Compare(a.InstallationID().String(), b.InstallationID().String()),
		strings.Compare(a.ContributionID.String(), b.ContributionID.String()),
	)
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
	var bindings []ContributionBinding
	for _, snapshot := range c.installations {
		for _, declaration := range snapshot.Selected.Declaration().Contributions {
			if !c.implements(snapshot, declaration, contract) {
				continue
			}
			binding, err := BindContribution(snapshot, declaration)
			if err != nil {
				return nil, err
			}
			bindings = append(bindings, binding)
		}
	}
	slices.SortFunc(bindings, compareBindings)
	return bindings, nil
}

func (c requirementCatalog) implements(snapshot plugin.Snapshot, declaration plugin.Contribution, contract *plugincontract.Capability) bool {
	if declaration.Contract != contract.Identity() || !snapshot.Installation.ServerEnabled(declaration.Server) {
		return false
	}
	config := contract.Config()
	if config.Composition != plugincontract.Selection {
		return true
	}
	choice, found := c.selections[config.Reference]
	return found && choice.Installation == snapshot.Installation.ID() && choice.Contribution == declaration.ID
}

func (c requirementCatalog) decorators(required plugin.Requirement, contract *plugincontract.Capability) ([]ContributionBinding, error) {
	composition, found := c.compositions[contract.Config().Reference]
	if !found {
		return nil, nil
	}
	if composition.ContractIdentity() != contract.Identity() {
		return nil, fmt.Errorf("%w: dependency %s composition contract differs", plugin.ErrUnavailable, required.ID)
	}
	return resolveCompositionMembers(composition, func(id identity.InstallationID) (plugin.Snapshot, bool, error) {
		snapshot, found := c.installations[id]
		return snapshot, found, nil
	})
}

func (c requirementCatalog) collaborators(root plugin.Snapshot, declaration plugin.Contribution, binding framehost.BindingSnapshot) ([]Collaborator, error) {
	resolved := make([]Collaborator, 0, len(declaration.Requires))
	for _, required := range declaration.Requires {
		chosen, found := capturedRequirement(root, declaration, required, binding)
		if !found {
			return nil, fmt.Errorf("%w: captured requirement is missing", plugin.ErrInvalid)
		}
		bindings := make([]ContributionBinding, 0, len(chosen.Providers))
		for _, provider := range chosen.Providers {
			actual, err := c.capturedProvider(provider, required)
			if err != nil {
				return nil, err
			}
			bindings = append(bindings, actual)
		}
		resolved = append(resolved, Collaborator{ID: required.ID, Optional: required.Optional, Bindings: bindings})
	}
	return resolved, nil
}

func capturedRequirement(root plugin.Snapshot, declaration plugin.Contribution, required plugin.Requirement, binding framehost.BindingSnapshot) (framehost.ImportBinding, bool) {
	var chosen framehost.ImportBinding
	found := false
	for _, unit := range binding.Units {
		if unit.Source.InstallationID != root.Installation.ID().Host() || unit.Source.Release != root.Selected.Digest() || unit.Source.UnitID != BackendUnit(declaration.Server) {
			continue
		}
		for _, slot := range unit.Imports {
			if slot.Slot == requirementSlot(declaration.ID, required.ID) {
				chosen, found = slot, true
				break
			}
		}
	}
	return chosen, found
}

func (c requirementCatalog) capturedProvider(provider framehost.ExportRef, required plugin.Requirement) (ContributionBinding, error) {
	id, err := identity.ParseHostInstallation(provider.InstallationID)
	if err != nil {
		return ContributionBinding{}, err
	}
	snapshot, found := c.installations[id]
	if !found || snapshot.Selected.Digest() != provider.Release {
		return ContributionBinding{}, plugin.ErrStale
	}
	contribution, found := snapshot.Selected.Contribution(plugin.ContributionID(provider.Export))
	if !found || BackendUnit(contribution.Server) != provider.UnitID || contribution.Contract != required.Contract {
		return ContributionBinding{}, plugin.ErrUnavailable
	}
	actual, err := BindContribution(snapshot, contribution)
	if err != nil {
		return ContributionBinding{}, err
	}
	source, err := actual.exportRef()
	if err != nil || source != provider {
		return ContributionBinding{}, fmt.Errorf("%w: captured provider contract differs", plugin.ErrInvalid)
	}
	return actual, nil
}

var errMissingRequirement = fmt.Errorf("%w: required dependency has no enabled implementation", plugin.ErrUnavailable)

func (c requirementCatalog) plan(ctx context.Context, host framehost.Host, root plugin.Snapshot, server mcpserver.ServerName) (framehost.BindingPlan, error) {
	unit := framehost.UnitRef{InstallationID: root.Installation.ID().Host(), Release: root.Selected.Digest(), UnitID: BackendUnit(server)}
	type entry struct {
		source framehost.UnitRef
		path   string
	}
	pending := []entry{{source: unit}}
	visited := map[framehost.UnitRef]bool{}
	choices := []framehost.BindingChoice{}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]
		current := next.source
		if visited[current] {
			continue
		}
		visited[current] = true
		id, err := identity.ParseHostInstallation(current.InstallationID)
		if err != nil {
			return framehost.BindingPlan{}, err
		}
		snapshot, found := c.installations[id]
		if !found || !snapshot.Installation.Enabled() || snapshot.Selected.Digest() != current.Release {
			return framehost.BindingPlan{}, fmt.Errorf("%s%s: %w", next.path, current, plugin.ErrUnavailable)
		}
		hosted, err := hostChoices(current, snapshot.Selected.Isolated())
		if err != nil {
			return framehost.BindingPlan{}, err
		}
		choices = append(choices, hosted...)
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			if BackendUnit(contribution.Server) != current.UnitID {
				continue
			}
			for _, required := range contribution.Requires {
				choice := framehost.BindingChoice{Unit: current, Slot: requirementSlot(contribution.ID, required.ID), Providers: []framehost.ExportRef{}}
				path := next.path + current.String() + " requires " + choice.Slot
				providers, err := c.candidates(required)
				if err != nil {
					return framehost.BindingPlan{}, fmt.Errorf("%s: %w", path, err)
				}
				if len(providers) == 0 && !required.Optional {
					return framehost.BindingPlan{}, fmt.Errorf("%s: %w", path, errMissingRequirement)
				}
				for _, provider := range providers {
					source, err := provider.exportRef()
					if err != nil {
						return framehost.BindingPlan{}, err
					}
					choice.Providers = append(choice.Providers, source)
					pending = append(pending, entry{source: source.UnitRef, path: path + ": "})
				}
				choices = append(choices, choice)
			}
		}
	}
	roots, err := backendExports(root, server)
	if err != nil {
		return framehost.BindingPlan{}, err
	}
	plan, err := host.PlanWith(ctx, "", choices, roots...)
	return plan, FrameworkError(err)
}

// hostChoices binds a backend's host imports to its own host unit. An isolated
// release receives no host services.
func hostChoices(source framehost.UnitRef, isolated bool) ([]framehost.BindingChoice, error) {
	server, err := BackendServer(source.UnitID)
	if err != nil {
		return nil, err
	}
	exports, err := HostExports()
	if err != nil {
		return nil, err
	}
	provider := framehost.UnitRef{InstallationID: source.InstallationID, Release: source.Release, UnitID: HostUnit(server)}
	choices := make([]framehost.BindingChoice, 0, len(exports))
	for _, export := range exports {
		choice := framehost.BindingChoice{Unit: source, Slot: export.Name, Providers: []framehost.ExportRef{}}
		if !isolated {
			choice.Providers = append(choice.Providers, provider.Export(export.Name, export.Contract))
		}
		choices = append(choices, choice)
	}
	return choices, nil
}

// backendExports roots a backend's plan at every export Runtime calls.
func backendExports(root plugin.Snapshot, server mcpserver.ServerName) ([]framehost.ExportRef, error) {
	source := framehost.UnitRef{InstallationID: root.Installation.ID().Host(), Release: root.Selected.Digest(), UnitID: BackendUnit(server)}
	roots := []framehost.ExportRef{}
	for _, name := range []string{backend.ReceiptsExport, backend.ToolsExport} {
		ref, err := BackendExport(source, name)
		if err != nil {
			return nil, err
		}
		roots = append(roots, ref)
	}
	for _, contribution := range root.Selected.Declaration().Contributions {
		if contribution.Server != server {
			continue
		}
		ref, err := contributionExport(source, contribution.ID, contribution.Contract)
		if err != nil {
			return nil, err
		}
		roots = append(roots, ref)
	}
	return roots, nil
}
