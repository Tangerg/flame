package plugins

import (
	"context"
	"errors"
	"fmt"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	framehost "github.com/Tangerg/frame/sdk/go/host"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/samber/lo"
)

type CompositionStore interface {
	Get(context.Context, string) (plugin.OrderedComposition, bool, error)
	List(context.Context) ([]plugin.OrderedComposition, error)
	Save(context.Context, plugin.OrderedComposition) error
}

type BindingsConfig struct {
	Host          framehost.Host
	Selections    SelectionStore
	Store         CompositionStore
	Installations Store
	ReadSnapshot  func(context.Context, func(context.Context) error) error
	Transact      func(context.Context, func(context.Context) error) error
	Publish       invalidation.Publish
}

type Bindings struct {
	host          framehost.Host
	selections    SelectionStore
	store         CompositionStore
	installations Store
	readSnapshot  func(context.Context, func(context.Context) error) error
	transact      func(context.Context, func(context.Context) error) error
	publish       invalidation.Publish
}

func NewBindings(cfg BindingsConfig) (*Bindings, error) {
	if !cfg.Host.Valid() || lo.IsNil(cfg.Selections) || lo.IsNil(cfg.Store) || lo.IsNil(cfg.Installations) || cfg.ReadSnapshot == nil || cfg.Transact == nil || cfg.Publish == nil {
		return nil, errors.New("plugins: host, selections, compositions, installations, transactions and invalidation are required")
	}
	return &Bindings{host: cfg.Host, selections: cfg.Selections,
		store: cfg.Store, installations: cfg.Installations, readSnapshot: cfg.ReadSnapshot,
		transact: cfg.Transact, publish: cfg.Publish,
	}, nil
}

func (c *Bindings) ListCompositions(ctx context.Context) ([]plugin.OrderedComposition, error) {
	return c.store.List(ctx)
}

func (c *Bindings) ResolveComposition(ctx context.Context, required *plugincontract.Capability) ([]ContributionBinding, error) {
	var bindings []ContributionBinding
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		var err error
		bindings, err = ResolveComposition(ctx, c.installations, c.store, required)
		return err
	})
	return bindings, err
}

func (c *Bindings) SetComposition(ctx context.Context, value plugin.OrderedComposition, reply operation.Reply[plugin.OrderedComposition]) error {
	if !value.Valid() {
		return plugin.ErrInvalid
	}
	err := c.transact(ctx, func(ctx context.Context) error {
		if _, err := bindComposition(ctx, c.installations, value); err != nil {
			return err
		}
		return reply(ctx, func(tx context.Context) (plugin.OrderedComposition, error) {
			return value, c.store.Save(tx, value)
		})
	})
	if err == nil {
		c.publish.Notify(invalidation.Notice{Resource: invalidation.Plugins})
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
	if value.ContractIdentity() != required.Identity() {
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
	contract, members := composition.ContractIdentity(), composition.Members()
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
		if !found || contribution.Contract != contract || !snapshot.Installation.ServerEnabled(contribution.Server) {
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
