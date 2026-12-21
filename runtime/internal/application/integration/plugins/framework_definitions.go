package plugins

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Frame identifies native setup callbacks by their original definition, including
// while a previous installation is draining. Those handles live with this Host.
type FrameworkDefinitions struct {
	host   framehost.Host
	serve  frame.SetupFunc
	mu     sync.Mutex
	native map[framevalue.Digest]*frame.Plugin
}

// serve sets up each backend's host unit.
func NewFrameworkDefinitions(host framehost.Host, serve frame.SetupFunc) (*FrameworkDefinitions, error) {
	if !host.Valid() || serve == nil {
		return nil, errors.New("plugins: framework host and host-unit setup are required")
	}
	return &FrameworkDefinitions{host: host, serve: serve, native: make(map[framevalue.Digest]*frame.Plugin)}, nil
}

func (d *FrameworkDefinitions) definition(release plugin.Release) (*frame.Plugin, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	digest := release.Digest()
	if original := d.native[digest]; original != nil {
		return original, nil
	}
	projection, err := ProjectFrameworkDeclaration(release.Declaration(), d.serve)
	if err != nil {
		return nil, err
	}
	definition, err := frame.Define(frame.Definition{Revision: digest, Units: projection.Units})
	if err != nil {
		return nil, err
	}
	if err := d.host.Register(projection.Contracts...); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(projection.Units, func(unit frame.Unit) bool { return unit.Setup != nil }) {
		d.native[digest] = definition
	}
	return definition, nil
}

func (d *FrameworkDefinitions) Restore(ctx context.Context, records []framehost.InstallationRecord, releases catalog) error {
	definitions := make([]*frame.Plugin, 0, len(records))
	for _, record := range records {
		if err := record.Release.Validate(); err != nil {
			return err
		}
		release, err := releases.Get(ctx, record.Release)
		if err != nil {
			return err
		}
		definition, err := d.definition(release)
		if err != nil {
			return err
		}
		definitions = append(definitions, definition)
	}
	return d.host.Restore(ctx, definitions)
}

func (d *FrameworkDefinitions) installationConfig(installation plugin.Installation, release plugin.Release) (framehost.InstallationConfig, error) {
	definition, err := d.definition(release)
	if err != nil {
		return framehost.InstallationConfig{}, err
	}
	configuration, err := EncodeFrameworkConfiguration(installation.Snapshot())
	if err != nil {
		return framehost.InstallationConfig{}, err
	}
	return framehost.InstallationConfig{
		ID: installation.ID().Host(), Plugin: definition, Configuration: configuration, Enabled: installation.Enabled(),
	}, nil
}

func (d *FrameworkDefinitions) install(ctx context.Context, installation plugin.Installation, release plugin.Release, intent InstallationIntent) error {
	config, err := d.installationConfig(installation, release)
	if err != nil {
		return err
	}
	intent.release = release
	config.Intent = intent
	_, err = d.host.Install(ctx, config)
	return err
}
