package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/samber/lo"
)

type CompositionStore interface {
	Get(context.Context, string) (plugin.OrderedComposition, bool, error)
	List(context.Context) ([]plugin.OrderedComposition, error)
	Save(context.Context, plugin.OrderedComposition) error
}

type BindingsConfig struct {
	Connector          connectorSelection
	Backends           backends
	SelectionResources func(string) []invalidation.Resource
	Host               framehost.Host
	Selections         SelectionStore
	Store              CompositionStore
	Installations      Store
	Publish            invalidation.Publish
}

type Bindings struct {
	connector          connectorSelection
	backends           backends
	selectionResources func(string) []invalidation.Resource
	host               framehost.Host
	selections         SelectionStore
	store              CompositionStore
	installations      Store
	publish            invalidation.Publish
}

func NewBindings(cfg BindingsConfig) (*Bindings, error) {
	if lo.IsNil(cfg.Connector) || lo.IsNil(cfg.Backends) || !cfg.Host.Valid() || lo.IsNil(cfg.Selections) || lo.IsNil(cfg.Store) || lo.IsNil(cfg.Installations) || cfg.Publish == nil || cfg.SelectionResources == nil {
		return nil, errors.New("plugins: connector, backends, host, selections, compositions, installations and invalidation are required")
	}
	return &Bindings{connector: cfg.Connector, backends: cfg.Backends, host: cfg.Host, selections: cfg.Selections,
		store: cfg.Store, installations: cfg.Installations,
		publish: cfg.Publish, selectionResources: cfg.SelectionResources,
	}, nil
}

type Composition struct {
	Contract   string
	Version    string
	Members    []Resolution
	Candidates []plugin.ContributionSource
}

func (b *Bindings) ListCompositions(ctx context.Context, contract string) ([]Composition, error) {
	catalog, err := readRequirementCatalog(ctx, b.installations, b.selections, b.store)
	if err != nil {
		return nil, err
	}
	rows, err := catalog.compositionRows()
	if err != nil {
		return nil, err
	}
	var result []Composition
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		if contract == "" || name == contract {
			result = append(result, rows[name])
		}
	}
	return result, nil
}

func (c requirementCatalog) compositionRows() (map[string]Composition, error) {
	rows := map[string]Composition{}
	for ref := range c.compositions {
		rows[ref] = Composition{Contract: ref}
	}
	err := c.eachCandidate(plugincontract.Decoration, func(source plugin.ContributionSource, _ plugin.Contribution, enabled bool) {
		row := rows[source.Contract]
		row.Contract = source.Contract
		if enabled {
			row.Candidates = append(row.Candidates, source)
		}
		rows[source.Contract] = row
	})
	if err != nil {
		return nil, err
	}
	for ref, row := range rows {
		row.resolve(c, c.compositions[ref])
		rows[ref] = row
	}
	return rows, nil
}

func (row *Composition) resolve(c requirementCatalog, stored plugin.OrderedComposition) {
	row.Members = nil
	for _, choice := range stored.Members() {
		row.Members = append(row.Members, c.resolve(choice, row.Candidates))
	}
	row.Version = c.bindingVersion(row.Contract, stored.Revision(), row.Candidates, row.Members...)
}

func (b *Bindings) ResolveComposition(ctx context.Context, ref string) ([]plugin.ContributionSource, bool, error) {
	rows, err := b.ListCompositions(ctx, ref)
	if err != nil {
		return nil, false, err
	}
	if len(rows) != 1 {
		return nil, false, plugin.ErrInvalid
	}
	var resolved []plugin.ContributionSource
	for _, member := range rows[0].Members {
		if member.Availability != plugin.Available {
			return nil, false, nil
		}
		resolved = append(resolved, member.Resolved)
	}
	return resolved, true, nil
}

func (b *Bindings) Compose(ctx context.Context, ref, version string, members []plugin.ContributionSource, reply operation.Reply[Composition]) error {
	var changed bool
	err := reply(ctx, func(tx context.Context) (Composition, error) {
		catalog, err := readRequirementCatalog(tx, b.installations, b.selections, b.store)
		if err != nil {
			return Composition{}, err
		}
		rows, err := catalog.compositionRows()
		if err != nil {
			return Composition{}, err
		}
		current, found := rows[ref]
		if !found {
			return Composition{}, plugin.ErrInvalid
		}
		if current.Version != version {
			return Composition{}, plugin.ErrStale
		}
		choices := make([]plugin.BindingChoice, len(members))
		for index, member := range members {
			choices[index] = member.Choice()
			if !slices.Contains(current.Candidates, member) {
				return Composition{}, catalog.invalidCandidate(member)
			}
		}
		if slices.Equal(choices, catalog.compositions[ref].Members()) && catalog.compositions[ref].Revision() != "" {
			return current, nil
		}
		value, err := plugin.NewOrderedComposition(ref, operation.Identity(tx), choices)
		if err != nil {
			return Composition{}, err
		}
		catalog.compositions[ref] = value
		if err := catalog.checkBindings(ref); err != nil {
			return Composition{}, err
		}
		if err := b.store.Save(tx, value); err != nil {
			return Composition{}, err
		}
		changed = true
		current.resolve(catalog, value)
		return current, nil
	})
	if err == nil && changed {
		b.realizeChoice(ctx)
		b.publish(invalidation.Notice{Resource: invalidation.Bindings})
	}
	return err
}

// realizeChoice gives the backends the collaborators of a committed choice,
// whatever its caller does now.
func (b *Bindings) realizeChoice(ctx context.Context) {
	ctx = context.WithoutCancel(ctx)
	if err := b.backends.Follow(ctx); err != nil {
		slog.WarnContext(ctx, "the backends could not follow a committed choice", telemetry.Error(err))
	}
}

func ResolveComposition(ctx context.Context, installations Store, compositions CompositionStore, required *plugincontract.Capability) ([]ContributionBinding, error) {
	if required == nil || required.Config().Composition != plugincontract.Decoration {
		return nil, plugin.ErrInvalid
	}
	var result []ContributionBinding
	err := installations.ReadSnapshot(ctx, func(tx context.Context) error {
		value, found, err := compositions.Get(tx, required.Config().Reference)
		if err != nil || !found {
			return err
		}
		if members := value.Members(); len(members) != 0 && members[0].ContractDigest != required.Identity().Digest() {
			return fmt.Errorf("%w: stored composition contract differs from the consumer requirement", plugin.ErrUnavailable)
		}
		result, err = resolveCompositionMembers(value, func(id identity.InstallationID) (plugin.Snapshot, bool, error) {
			return installations.Get(tx, id)
		})
		return err
	})
	return result, err
}

func resolveCompositionMembers(composition plugin.OrderedComposition, snapshotFor func(identity.InstallationID) (plugin.Snapshot, bool, error)) ([]ContributionBinding, error) {
	members := composition.Members()
	bindings := make([]ContributionBinding, 0, len(members))
	for _, member := range members {
		snapshot, found, err := snapshotFor(member.Installation)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("%w: composition member installation is absent", plugin.ErrUnavailable)
		}
		contribution, state := member.Resolve(snapshot)
		if state != plugin.Available {
			return nil, fmt.Errorf("%w: composition member is not admitted", plugin.ErrUnavailable)
		}
		binding, err := BindContribution(snapshot, contribution)
		if err != nil {
			return nil, err
		}
		bindings = append(bindings, binding)
	}
	return bindings, nil
}
