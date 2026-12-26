package pluginbrowser

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	framebrowser "github.com/Tangerg/frame/runtime/browser"
	framehost "github.com/Tangerg/frame/runtime/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type Source struct{ installations plugins.Store }

func NewSource(installations plugins.Store) (*Source, error) {
	if lo.IsNil(installations) {
		return nil, errors.New("plugin browser: installations are required")
	}
	return &Source{installations: installations}, nil
}

func (s *Source) component(ctx context.Context, binding framehost.UnitBinding) (plugin.Snapshot, plugin.ClientComponent, error) {
	id, err := identity.ParseHostInstallation(binding.Source.InstallationID)
	if err != nil {
		return plugin.Snapshot{}, plugin.ClientComponent{}, err
	}
	componentID, err := plugins.ComponentID(binding.Source.UnitID)
	if err != nil {
		return plugin.Snapshot{}, plugin.ClientComponent{}, err
	}
	digest := binding.Source.Release
	if err := digest.Validate(); err != nil {
		return plugin.Snapshot{}, plugin.ClientComponent{}, err
	}
	snapshot, found, err := s.installations.Get(ctx, id)
	if err != nil {
		return plugin.Snapshot{}, plugin.ClientComponent{}, err
	}
	if !found {
		return plugin.Snapshot{}, plugin.ClientComponent{}, plugin.ErrNotFound
	}
	component, err := snapshot.Installation.AuthorizeComponent(snapshot.Selected, digest, componentID)
	if err != nil {
		return plugin.Snapshot{}, plugin.ClientComponent{}, err
	}
	configuration, err := plugins.EncodeFrameworkConfiguration(snapshot.Installation)
	if err != nil || framevalue.Hash(configuration) != binding.Configuration {
		return plugin.Snapshot{}, plugin.ClientComponent{}, errors.Join(framehost.ErrStaleBinding, err)
	}
	return snapshot, component, nil
}

func (s *Source) Module(ctx context.Context, binding framehost.UnitBinding) (framebrowser.Artifact, error) {
	snapshot, component, err := s.component(ctx, binding)
	if err != nil {
		return framebrowser.Artifact{}, err
	}
	entry, found := snapshot.Selected.Asset(component.ID, component.Entry)
	if !found {
		return framebrowser.Artifact{}, plugin.ErrAssetForbidden
	}
	return framebrowser.Artifact{Path: entry.Path, Digest: entry.Digest}, nil
}

type componentConfiguration struct {
	ComponentID   string   `json:"componentId"`
	Export        string   `json:"export"`
	ModuleProfile string   `json:"moduleProfile"`
	SharedModules []string `json:"sharedModules"`
}

func (s *Source) Configuration(ctx context.Context, setup framehost.Setup) ([]byte, error) {
	if !setup.Valid() {
		return nil, plugin.ErrInvalid
	}
	snapshot, component, err := s.component(ctx, setup.Binding())
	if err != nil {
		return nil, err
	}
	module, _ := snapshot.Selected.Module(component.ID)
	encoded, err := framevalue.EncodeJSON(componentConfiguration{
		ComponentID: component.ID.String(), Export: component.Export,
		ModuleProfile: module.Profile, SharedModules: module.Shared,
	})
	if err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}
