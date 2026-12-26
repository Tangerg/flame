package plugins

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type Store interface {
	ReadSnapshot(context.Context, func(context.Context) error) error
	List(context.Context) ([]plugin.Snapshot, error)
	Get(context.Context, identity.InstallationID) (plugin.Snapshot, bool, error)
}

// Registry says what the installed plugins run with.
type Registry struct {
	framework     framehost.Host
	installations Store
	selections    SelectionStore
	compositions  CompositionStore
}

func NewRegistry(host framehost.Host, installations Store, selections SelectionStore, compositions CompositionStore) (*Registry, error) {
	if !host.Valid() || lo.IsNil(installations) || lo.IsNil(selections) || lo.IsNil(compositions) {
		return nil, errors.New("plugins: registry requires the framework host, installations, selections and compositions")
	}
	return &Registry{framework: host, installations: installations, selections: selections, compositions: compositions}, nil
}

func (r *Registry) ComponentPlan(ctx context.Context, realm framehost.RealmID, id identity.InstallationID, digest framevalue.Digest, component plugin.ContributionID, scope extension.ComponentScope) (framehost.BindingPlan, plugin.ClientComponent, error) {
	snapshot, found, err := r.installations.Get(ctx, id)
	if err != nil {
		return framehost.BindingPlan{}, plugin.ClientComponent{}, err
	}
	if !found {
		return framehost.BindingPlan{}, plugin.ClientComponent{}, plugin.ErrNotFound
	}
	entry, err := snapshot.Installation.AuthorizeComponent(snapshot.Selected, digest, component)
	if err == nil && entry.Scope != scope {
		err = plugin.ErrInvalid
	}
	if err != nil {
		return framehost.BindingPlan{}, plugin.ClientComponent{}, err
	}
	contract, err := ComponentContract()
	if err != nil {
		return framehost.BindingPlan{}, plugin.ClientComponent{}, err
	}
	unit := frame.UnitRef{InstallationID: id.Host(), Release: digest, UnitID: ComponentUnit(component)}
	plan, err := r.framework.Plan(ctx, framehost.PlanRequest{Realm: realm, Roots: []frame.ExportRef{unit.Export(extension.ComponentExport, contract.Ref())}})
	return plan, entry, err
}
