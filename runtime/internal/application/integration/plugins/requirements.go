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

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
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
	plan, err := catalog.plan(ctx, b.host, root, declared.Server)
	if errors.Is(err, ErrDependencyMissing) {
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
	return found && choice.Matches(snapshot, declaration)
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

func (c requirementCatalog) capturedProvider(provider frame.ExportRef, required plugin.Requirement) (ContributionBinding, error) {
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

func (c requirementCatalog) plan(ctx context.Context, host framehost.Host, root plugin.Snapshot, server mcpserver.ServerName) (framehost.BindingPlan, error) {
	choices, err := c.dependencies(root, server)
	if err != nil {
		return framehost.BindingPlan{}, err
	}
	roots, err := backendExports(root, server)
	if err != nil {
		return framehost.BindingPlan{}, err
	}
	plan, err := host.Plan(ctx, framehost.PlanRequest{Roots: roots, Choices: choices})
	return plan, FrameworkError(err)
}

// Resolve one graph both for admission and for Frame capture. This step
// needs only the catalog snapshot and never re-enters Frame admission.
func (c requirementCatalog) dependencies(root plugin.Snapshot, server mcpserver.ServerName) ([]framehost.BindingChoice, error) {
	var choices []framehost.BindingChoice
	visiting := map[frame.UnitRef]bool{}
	var visit func(plugin.Snapshot, mcpserver.ServerName) error
	visit = func(snapshot plugin.Snapshot, name mcpserver.ServerName) error {
		unit := frame.UnitRef{InstallationID: snapshot.Installation.ID().Host(), Release: snapshot.Selected.Digest(), UnitID: BackendUnit(name)}
		if active, seen := visiting[unit]; seen {
			if active {
				return fmt.Errorf("%w: cyclic dependency at %s", plugin.ErrInvalid, unit)
			}
			return nil
		}
		if !snapshot.Installation.ServerEnabled(name) {
			return errors.Join(ErrDependencyMissing, plugin.ErrUnavailable)
		}
		visiting[unit] = true
		hosted, err := hostChoices(unit, snapshot.Selected.Isolated())
		if err != nil {
			return err
		}
		choices = append(choices, hosted...)
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			if contribution.Server != name {
				continue
			}
			for _, required := range contribution.Requires {
				choice := framehost.BindingChoice{Unit: unit, Slot: requirementSlot(contribution.ID, required.ID), Providers: []frame.ExportRef{}}
				providers, err := c.candidates(required)
				if err != nil {
					return fmt.Errorf("%s requires %s: %w", unit, choice.Slot, err)
				}
				if len(providers) == 0 && !required.Optional {
					return fmt.Errorf("%s requires %s: %w", unit, choice.Slot, errors.Join(ErrDependencyMissing, plugin.ErrUnavailable))
				}
				for _, provider := range providers {
					source, err := provider.exportRef()
					if err != nil {
						return err
					}
					choice.Providers = append(choice.Providers, source)
					if err := visit(c.installations[provider.InstallationID()], provider.ServerID().Name()); err != nil {
						return fmt.Errorf("%s requires %s: %w", unit, choice.Slot, err)
					}
				}
				choices = append(choices, choice)
			}
		}
		visiting[unit] = false
		return nil
	}
	if err := visit(root, server); err != nil {
		return nil, err
	}
	return choices, nil
}

func hostChoices(source frame.UnitRef, isolated bool) ([]framehost.BindingChoice, error) {
	server, err := BackendServer(source.UnitID)
	if err != nil {
		return nil, err
	}
	exports, err := HostExports()
	if err != nil {
		return nil, err
	}
	provider := frame.UnitRef{InstallationID: source.InstallationID, Release: source.Release, UnitID: HostUnit(server)}
	choices := make([]framehost.BindingChoice, 0, len(exports))
	for _, export := range exports {
		choice := framehost.BindingChoice{Unit: source, Slot: export.Name, Providers: []frame.ExportRef{}}
		if !isolated {
			choice.Providers = append(choice.Providers, provider.Export(export.Name, export.Contract))
		}
		choices = append(choices, choice)
	}
	return choices, nil
}

// backendExports roots a backend's plan at every export Runtime calls.
func backendExports(root plugin.Snapshot, server mcpserver.ServerName) ([]frame.ExportRef, error) {
	source := frame.UnitRef{InstallationID: root.Installation.ID().Host(), Release: root.Selected.Digest(), UnitID: BackendUnit(server)}
	roots := []frame.ExportRef{}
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
