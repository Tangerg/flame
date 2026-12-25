package plugins

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Graph is all that decides which processes serve a backend: its release, the
// providers of every import that it reaches, and the configuration that each of
// their installations runs under.
type Graph struct {
	root           plugin.Snapshot
	server         mcpserver.ServerName
	collaborators  []mcpserver.ID
	choices        []framehost.BindingChoice
	configurations map[frame.InstallationID]framevalue.Digest
}

func (g *Graph) Installation() plugin.Snapshot { return g.root }

func (g *Graph) Unit() frame.UnitRef { return backendUnitRef(g.root, g.server) }

// Collaborators are the other backends that the Graph reaches.
func (g *Graph) Collaborators() []mcpserver.ID { return slices.Clone(g.collaborators) }

func (g *Graph) Equal(other *Graph) bool {
	return g.Unit() == other.Unit() && maps.Equal(g.configurations, other.configurations) &&
		slices.EqualFunc(g.choices, other.choices, func(a, b framehost.BindingChoice) bool {
			return a.Unit == b.Unit && a.Slot == b.Slot && slices.Equal(a.Providers, b.Providers)
		})
}

// Plan fails while an instance of one of the backends still runs with other
// providers.
func (g *Graph) Plan(ctx context.Context, host framehost.Host) (framehost.BindingPlan, error) {
	roots, err := backendExports(g.root, g.server)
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

// Backend names the Graph of a backend, unless it cannot run with the plugins as
// they are.
func (g Graphs) Backend(id mcpserver.ID) (*Graph, error) {
	installation, _ := id.Origin().Installation()
	root, found := g.catalog.installations[installation]
	if _, declared := root.Selected.Server(id.Name()); !found || !declared {
		return nil, plugin.Missing.Require(id.Name().String())
	}
	title := root.Selected.Label().Title
	if !root.Installation.ServerEnabled(id.Name()) {
		return nil, plugin.Disabled.Require(title)
	}
	graph, err := g.catalog.graph(root, id.Name())
	if errors.Is(err, plugin.ErrUnavailable) {
		return nil, plugin.NotRunning(title, err)
	}
	return graph, err
}

// Eager lists the enabled backends that run before their first use. A backend
// of an isolated release always waits for one.
func (g Graphs) Eager() ([]mcpserver.ID, error) {
	var eager []mcpserver.ID
	for _, snapshot := range g.catalog.installations {
		if snapshot.Selected.Isolated() {
			continue
		}
		for _, server := range snapshot.Selected.Servers() {
			if server.OnDemand || !snapshot.Installation.ServerEnabled(server.Name) {
				continue
			}
			id, err := snapshot.Installation.ServerID(server.Name)
			if err != nil {
				return nil, err
			}
			eager = append(eager, id)
		}
	}
	slices.SortFunc(eager, mcpserver.ID.Compare)
	return eager, nil
}

// graph needs only the catalog, so a commit can check it inside Frame's
// admission.
func (c requirementCatalog) graph(root plugin.Snapshot, server mcpserver.ServerName) (*Graph, error) {
	graph := &Graph{root: root, server: server, configurations: map[frame.InstallationID]framevalue.Digest{}}
	visiting := map[frame.UnitRef]bool{}
	var visit func(plugin.Snapshot, mcpserver.ServerName) error
	visit = func(snapshot plugin.Snapshot, name mcpserver.ServerName) error {
		unit := backendUnitRef(snapshot, name)
		if active, seen := visiting[unit]; seen {
			if active {
				return fmt.Errorf("%w: cyclic dependency at %s", plugin.ErrInvalid, unit)
			}
			return nil
		}
		if !snapshot.Installation.ServerEnabled(name) {
			return fmt.Errorf("%w: %w", ErrDependencyMissing, plugin.Disabled.Require(snapshot.Selected.Label().Title))
		}
		visiting[unit] = true
		configuration, err := EncodeFrameworkConfiguration(snapshot.Installation.Snapshot())
		if err != nil {
			return err
		}
		graph.configurations[unit.InstallationID] = framevalue.Hash(configuration)
		hosted, err := hostChoices(unit, snapshot.Selected.Isolated())
		if err != nil {
			return err
		}
		graph.choices = append(graph.choices, hosted...)
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			if contribution.Server != name {
				continue
			}
			for _, required := range contribution.Requires {
				choice := framehost.BindingChoice{Unit: unit, Slot: requirementSlot(contribution.ID, required.ID), Providers: []frame.ExportRef{}}
				providers, err := c.providers(required)
				if err != nil {
					return fmt.Errorf("%s requires %s: %w", unit, choice.Slot, err)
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
					if !slices.Contains(graph.collaborators, provider.ServerID()) {
						graph.collaborators = append(graph.collaborators, provider.ServerID())
					}
				}
				graph.choices = append(graph.choices, choice)
			}
		}
		visiting[unit] = false
		return nil
	}
	if err := visit(root, server); err != nil {
		return nil, err
	}
	return graph, nil
}

func backendUnitRef(snapshot plugin.Snapshot, server mcpserver.ServerName) frame.UnitRef {
	return frame.UnitRef{InstallationID: snapshot.Installation.ID().Host(), Release: snapshot.Selected.Digest(), UnitID: BackendUnit(server)}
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
	source := backendUnitRef(root, server)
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
