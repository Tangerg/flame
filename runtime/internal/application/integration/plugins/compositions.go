package plugins

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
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
	SelectionResources func(string) []invalidation.Resource
	Host               framehost.Host
	Selections         SelectionStore
	Store              CompositionStore
	Installations      Store
	ReadSnapshot       func(context.Context, func(context.Context) error) error
	Publish            invalidation.Publish
}

type Bindings struct {
	connector          connectorSelection
	selectionResources func(string) []invalidation.Resource
	host               framehost.Host
	selections         SelectionStore
	store              CompositionStore
	installations      Store
	readSnapshot       func(context.Context, func(context.Context) error) error
	publish            invalidation.Publish
}

func NewBindings(cfg BindingsConfig) (*Bindings, error) {
	if lo.IsNil(cfg.Connector) || !cfg.Host.Valid() || lo.IsNil(cfg.Selections) || lo.IsNil(cfg.Store) || lo.IsNil(cfg.Installations) || cfg.ReadSnapshot == nil || cfg.Publish == nil || cfg.SelectionResources == nil {
		return nil, errors.New("plugins: host, selections, compositions, installations, transactions and invalidation are required")
	}
	return &Bindings{connector: cfg.Connector, host: cfg.Host, selections: cfg.Selections,
		store: cfg.Store, installations: cfg.Installations, readSnapshot: cfg.ReadSnapshot,
		publish: cfg.Publish, selectionResources: cfg.SelectionResources,
	}, nil
}

type Composition struct {
	Contract   string
	Version    string
	Members    []plugin.ContributionSource
	Candidates []plugin.ContributionSource
}

func (b *Bindings) ListCompositions(ctx context.Context, contract string) ([]Composition, error) {
	catalog, err := b.catalog(ctx)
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
	for ref, stored := range c.compositions {
		rows[ref] = Composition{Contract: ref, Members: stored.Members()}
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
		row.Version = c.bindingVersion(ref, c.compositions[ref].Revision(), row.Candidates)
		rows[ref] = row
	}
	return rows, nil
}

func (b *Bindings) ResolveComposition(ctx context.Context, ref string) (Composition, bool, error) {
	rows, err := b.ListCompositions(ctx, ref)
	if err != nil {
		return Composition{}, false, err
	}
	if len(rows) != 1 {
		return Composition{}, false, plugin.ErrInvalid
	}
	row := rows[0]
	for _, member := range row.Members {
		if !slices.Contains(row.Candidates, member) {
			return row, false, nil
		}
	}
	return row, true, nil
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
		for _, member := range members {
			if !slices.Contains(current.Candidates, member) {
				return Composition{}, catalog.invalidCandidate(member)
			}
		}
		if slices.Equal(members, current.Members) && catalog.compositions[ref].Revision() != "" {
			return current, nil
		}
		value, err := plugin.NewOrderedComposition(ref, operation.Identity(tx), members)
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
		current.Members = value.Members()
		current.Version = catalog.bindingVersion(ref, value.Revision(), current.Candidates)
		return current, nil
	})
	if err == nil && changed {
		b.publish(invalidation.Notice{Resource: invalidation.Bindings})
	}
	return err
}

func ResolveComposition(ctx context.Context, installations Store, compositions CompositionStore, required *plugincontract.Capability) ([]ContributionBinding, error) {
	if required == nil || required.Config().Composition != plugincontract.Decoration {
		return nil, plugin.ErrInvalid
	}
	value, found, err := compositions.Get(ctx, required.Config().Reference)
	if err != nil {
		return nil, err
	}
	if !found {
		return []ContributionBinding{}, nil
	}
	if members := value.Members(); len(members) != 0 && members[0].ContractDigest != required.Identity().Digest() {
		return nil, fmt.Errorf("%w: stored composition contract differs from the consumer requirement", plugin.ErrUnavailable)
	}
	return bindComposition(ctx, installations, value)
}

func bindComposition(ctx context.Context, installations Store, composition plugin.OrderedComposition) ([]ContributionBinding, error) {
	return resolveCompositionMembers(composition, func(id identity.InstallationID) (plugin.Snapshot, bool, error) {
		return installations.Get(ctx, id)
	})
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
		contribution, found := snapshot.Selected.Contribution(member.Contribution)
		if !found || !member.Matches(snapshot, contribution) || !snapshot.Installation.ServerEnabled(contribution.Server) {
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
