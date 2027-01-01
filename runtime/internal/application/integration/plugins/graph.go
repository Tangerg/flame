package plugins

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Graph is all that decides which processes serve a backend: its release, the
// providers of every import that it reaches, and the configuration that each of
// their installations runs under.
type Graph struct {
	root           plugin.Snapshot
	collaborators  []identity.InstallationID
	choices        []framehost.BindingChoice
	configurations map[plugin.Dependency]framevalue.Digest
}

func (g *Graph) Snapshot() plugin.Snapshot { return g.root }

func (g *Graph) Owner() plugin.Dependency { return g.root.Installation.Dependency() }

func (g *Graph) Title() string { return g.root.Selected.Label().Title }

func (g *Graph) Unit() frame.UnitRef { return backendUnitRef(g.root) }

// Collaborators are the plugins of the other backends that the Graph reaches.
func (g *Graph) Collaborators() []identity.InstallationID { return slices.Clone(g.collaborators) }

// DependsOn includes indirect providers at the exact release this graph uses.
func (g *Graph) DependsOn(provider plugin.Dependency) bool {
	_, found := g.configurations[provider]
	return found && provider != g.Owner()
}

func (g *Graph) Equal(other *Graph) bool {
	return g.Unit() == other.Unit() && maps.Equal(g.configurations, other.configurations) &&
		slices.EqualFunc(g.choices, other.choices, func(a, b framehost.BindingChoice) bool {
			return a.Unit == b.Unit && a.Slot == b.Slot && slices.Equal(a.Providers, b.Providers)
		})
}

// Plan fails while an instance of one of the backends still runs with other
// providers.
func (g *Graph) Plan(ctx context.Context, host framehost.Host) (framehost.BindingPlan, error) {
	roots, err := backendExports(g.root)
	if err != nil {
		return framehost.BindingPlan{}, err
	}
	plan, err := host.Plan(ctx, framehost.PlanRequest{Roots: roots, Choices: g.choices})
	return plan, FrameworkError(err)
}

// Graphs names the Graph of each backend from one reading of the installed
// plugins and of the user's choices between them.
type Graphs struct{ catalog requirementCatalog }

func (r *Registry) Graphs(ctx context.Context) (Graphs, error) {
	catalog, err := readRequirementCatalog(ctx, r.installations, r.selections, r.compositions)
	return Graphs{catalog: catalog}, err
}

// Backend names the Graph of a plugin's backend, unless it cannot run with the
// plugins as they are.
func (g Graphs) Backend(id identity.InstallationID) (*Graph, error) {
	root, found := g.catalog.installations[id]
	if !found {
		return nil, plugin.Missing.Require(id.String())
	}
	title := root.Selected.Label().Title
	if _, serves := root.Selected.Backend(); !serves {
		return nil, plugin.Incompatible.Require(title)
	}
	if !root.Installation.Enabled() {
		return nil, plugin.Disabled.Require(title)
	}
	graph, err := g.catalog.graph(root)
	if errors.Is(err, plugin.ErrUnavailable) {
		return nil, plugin.NotRunning(title, err)
	}
	return graph, err
}

// Enabled lists the enabled plugins that have a backend.
func (g Graphs) Enabled() []identity.InstallationID {
	return g.enabled(func(plugin.Release, plugin.Backend) bool { return true })
}

// Eager lists the enabled plugins whose backend runs before its first use. That
// of an isolated release always waits for one.
func (g Graphs) Eager() []identity.InstallationID {
	return g.enabled(func(release plugin.Release, declared plugin.Backend) bool {
		return !declared.OnDemand && !release.Isolated()
	})
}

func (g Graphs) enabled(which func(plugin.Release, plugin.Backend) bool) []identity.InstallationID {
	var ids []identity.InstallationID
	for id, snapshot := range g.catalog.installations {
		if declared, serves := snapshot.Selected.Backend(); serves && snapshot.Installation.Enabled() && which(snapshot.Selected, declared) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b identity.InstallationID) int { return strings.Compare(a.String(), b.String()) })
	return ids
}

// graph needs only the catalog, so a commit can check it inside Frame's
// admission.
func (c requirementCatalog) graph(root plugin.Snapshot) (*Graph, error) {
	graph := &Graph{root: root, configurations: map[plugin.Dependency]framevalue.Digest{}}
	visiting := map[identity.InstallationID]bool{}
	var visit func(plugin.Snapshot) error
	visit = func(snapshot plugin.Snapshot) error {
		id, unit := snapshot.Installation.ID(), backendUnitRef(snapshot)
		if active, seen := visiting[id]; seen {
			if active {
				return plugin.Refuse(fmt.Errorf("%s needs a plugin that needs it in turn", snapshot.Selected.Label().Title))
			}
			return nil
		}
		if !snapshot.Installation.Enabled() {
			return fmt.Errorf("%w: %w", ErrDependencyMissing, plugin.Disabled.Require(snapshot.Selected.Label().Title))
		}
		visiting[id] = true
		configuration, err := EncodeFrameworkConfiguration(snapshot.Installation)
		if err != nil {
			return err
		}
		graph.configurations[snapshot.Installation.Dependency()] = framevalue.Hash(configuration)
		hosted, err := hostChoices(unit, snapshot.Selected.Isolated())
		if err != nil {
			return err
		}
		graph.choices = append(graph.choices, hosted...)
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			for _, required := range contribution.Requires {
				choice := framehost.BindingChoice{Unit: unit, Slot: requirementSlot(contribution.ID, required.ID), Providers: []frame.ExportRef{}}
				providers, err := c.providers(required)
				if err != nil {
					return fmt.Errorf("%s requires %s: %w", unit, choice.Slot, err)
				}
				for _, provider := range providers {
					collaborator := c.installations[provider.Installation]
					source, err := contributionExport(backendUnitRef(collaborator), provider.Contribution, required.Contract)
					if err != nil {
						return err
					}
					choice.Providers = append(choice.Providers, source)
					if err := visit(collaborator); err != nil {
						return fmt.Errorf("%s requires %s: %w", unit, choice.Slot, err)
					}
				}
				graph.choices = append(graph.choices, choice)
			}
		}
		if id != root.Installation.ID() {
			graph.collaborators = append(graph.collaborators, id)
		}
		visiting[id] = false
		return nil
	}
	if err := visit(root); err != nil {
		return nil, err
	}
	return graph, nil
}

func backendUnitRef(snapshot plugin.Snapshot) frame.UnitRef {
	return frame.UnitRef{InstallationID: snapshot.Installation.ID().Host(), Release: snapshot.Selected.Digest(), UnitID: process.UnitID}
}

func hostChoices(source frame.UnitRef, isolated bool) ([]framehost.BindingChoice, error) {
	contracts, err := fixedBackendContracts()
	if err != nil {
		return nil, err
	}
	provider := frame.UnitRef{InstallationID: source.InstallationID, Release: source.Release, UnitID: HostUnit}
	choices := make([]framehost.BindingChoice, 0, len(contracts.host))
	for _, export := range contracts.host {
		choice := framehost.BindingChoice{Unit: source, Slot: export.Name, Providers: []frame.ExportRef{}}
		if !isolated {
			choice.Providers = append(choice.Providers, provider.Export(export.Name, export.Contract))
		}
		choices = append(choices, choice)
	}
	return choices, nil
}

// backendExports roots a backend's plan at every export Runtime calls.
func backendExports(root plugin.Snapshot) ([]frame.ExportRef, error) {
	contracts, err := fixedBackendContracts()
	if err != nil {
		return nil, err
	}
	source := backendUnitRef(root)
	contributions := root.Selected.Declaration().Contributions
	roots := make([]frame.ExportRef, 0, len(contracts.backend)+len(contributions))
	for _, export := range contracts.backend {
		roots = append(roots, source.Export(export.Name, export.Contract))
	}
	for _, contribution := range contributions {
		ref, err := contributionExport(source, contribution.ID, contribution.Contract)
		if err != nil {
			return nil, err
		}
		roots = append(roots, ref)
	}
	return roots, nil
}
