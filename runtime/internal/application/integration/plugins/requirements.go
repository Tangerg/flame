package plugins

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/sdk/go/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type Collaborator struct {
	ID       plugin.ContributionID
	Bindings []ContributionBinding
}

type requirementCatalog struct {
	installations map[identity.InstallationID]plugin.Snapshot
	selections    map[string]plugin.SelectionRecord
	compositions  map[string]plugin.OrderedComposition
}

func ResolveRequirements(ctx context.Context, host framehost.Host, store Store, selections SelectionStore, compositions CompositionStore, installation identity.InstallationID, digest framevalue.Digest, contribution plugin.ContributionID) ([]Collaborator, error) {
	if !host.Valid() {
		return nil, plugin.ErrInvalid
	}
	catalog, err := readRequirementCatalog(ctx, store, selections, compositions)
	if err != nil {
		return nil, err
	}
	root, found := catalog.installations[installation]
	if !found {
		return nil, plugin.ErrNotFound
	}
	if root.Selected.Digest() != digest {
		return nil, plugin.ErrStale
	}
	declared, found := root.Selected.Contribution(contribution)
	if !found {
		return nil, plugin.ErrNotFound
	}
	if !root.Installation.ServerEnabled(declared.Server) {
		return nil, plugin.ErrDisabled
	}
	plan, err := catalog.plan(ctx, host, root, declared.Server)
	if err != nil {
		return nil, err
	}
	binding, err := plan.Snapshot()
	if err != nil {
		return nil, err
	}
	return catalog.collaborators(root, declared, binding)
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

func (c requirementCatalog) binding(snapshot plugin.Snapshot, declaration plugin.Contribution) (ContributionBinding, error) {
	id, err := snapshot.Installation.ServerID(declaration.Server)
	if err != nil {
		return ContributionBinding{}, err
	}
	return ContributionBinding{InstallationID: snapshot.Installation.ID(), ContributionID: declaration.ID, Digest: snapshot.Selected.Digest(), ServerID: id, ServerName: declaration.Server, Contract: declaration.Contract}, nil
}

func compareBindings(a, b ContributionBinding) int {
	return cmp.Or(
		strings.Compare(a.InstallationID.String(), b.InstallationID.String()),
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
			binding, err := c.binding(snapshot, declaration)
			if err != nil {
				return nil, err
			}
			bindings = append(bindings, binding)
		}
	}
	slices.SortFunc(bindings, compareBindings)
	if len(bindings) == 0 && !required.Optional {
		return nil, fmt.Errorf("%w: required dependency %s (%s) has no enabled implementation", plugin.ErrUnavailable, required.ID, config.Reference)
	}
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
		if required.Optional {
			return []ContributionBinding{}, nil
		}
		return nil, fmt.Errorf("%w: dependency %s needs an explicit decoration composition", plugin.ErrUnavailable, required.ID)
	}
	if composition.ContractIdentity() != contract.Identity() {
		return nil, fmt.Errorf("%w: dependency %s composition contract differs", plugin.ErrUnavailable, required.ID)
	}
	bindings, err := resolveCompositionMembers(composition, func(id identity.InstallationID) (plugin.Snapshot, bool, error) {
		snapshot, found := c.installations[id]
		return snapshot, found, nil
	})
	if err != nil {
		return nil, err
	}
	if len(bindings) == 0 && !required.Optional {
		return nil, fmt.Errorf("%w: required dependency %s composition is empty", plugin.ErrUnavailable, required.ID)
	}
	return bindings, nil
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
		resolved = append(resolved, Collaborator{ID: required.ID, Bindings: bindings})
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
	actual, err := c.binding(snapshot, contribution)
	if err != nil {
		return ContributionBinding{}, err
	}
	source, err := ContributionSource(actual)
	if err != nil || source != provider {
		return ContributionBinding{}, fmt.Errorf("%w: captured provider contract differs", plugin.ErrInvalid)
	}
	return actual, nil
}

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
		hosted, err := hostChoices(current, snapshot.Selected.Declaration().Isolated)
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
				for _, provider := range providers {
					source, err := ContributionSource(provider)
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
	runtime, hosted, err := HostExports()
	if err != nil {
		return nil, err
	}
	provider := framehost.UnitRef{InstallationID: source.InstallationID, Release: source.Release, UnitID: HostUnit(server)}
	choices := make([]framehost.BindingChoice, 0, 2)
	for _, export := range []framehost.ExportDeclaration{runtime, hosted} {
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
		ref, err := ContributionSource(ContributionBinding{InstallationID: root.Installation.ID(), Digest: root.Selected.Digest(), ServerName: server, ContributionID: contribution.ID, Contract: contribution.Contract})
		if err != nil {
			return nil, err
		}
		roots = append(roots, ref)
	}
	return roots, nil
}
