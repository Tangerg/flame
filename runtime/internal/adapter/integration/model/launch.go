package model

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

// launchConnections lays the connections Flame was launched with under the saved
// ones.
type launchConnections struct {
	saved    models.ProviderRegistry
	launched map[string]provider.Connection
}

func WithLaunchConnections(saved models.ProviderRegistry, launched map[string]provider.Connection) models.ProviderRegistry {
	return &launchConnections{saved: saved, launched: launched}
}

func (l *launchConnections) under(entry provider.Provider) provider.Provider {
	return entry.LaunchedWith(l.launched[entry.ID()])
}

func (l *launchConnections) Get(ctx context.Context, id string) (provider.Provider, error) {
	entry, err := l.saved.Get(ctx, id)
	if err != nil {
		return provider.Provider{}, err
	}
	return l.under(entry), nil
}

func (l *launchConnections) List(ctx context.Context) ([]provider.Provider, error) {
	entries, err := l.saved.List(ctx)
	if err != nil {
		return nil, err
	}
	changed := make(map[string]bool, len(entries))
	for index, entry := range entries {
		entries[index] = l.under(entry)
		changed[entry.ID()] = true
	}
	for id := range l.launched {
		if changed[id] {
			continue
		}
		entry, err := provider.New(id)
		if err != nil {
			return nil, err
		}
		entries = append(entries, l.under(entry))
	}
	return entries, nil
}

func (l *launchConnections) Update(ctx context.Context, id string, change func(provider.Provider) (provider.Provider, error)) (provider.Provider, error) {
	entry, err := l.saved.Update(ctx, id, func(entry provider.Provider) (provider.Provider, error) {
		return change(l.under(entry))
	})
	if err != nil {
		return provider.Provider{}, err
	}
	return l.under(entry), nil
}

// launchModel offers the model Flame was launched with until a person decides
// about the role.
type launchModel struct {
	models.RoleStore
	selection flamemodel.Selection
}

func WithLaunchModel(role models.RoleStore, selection flamemodel.Selection) models.RoleStore {
	return launchModel{RoleStore: role, selection: selection}
}

func (l launchModel) Read(ctx context.Context) (modelref.RoleSetting, error) {
	setting, err := l.RoleStore.Read(ctx)
	if err == nil && !setting.Decided {
		setting.Selection = l.selection
	}
	return setting, err
}
