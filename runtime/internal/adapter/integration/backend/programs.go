package backend

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/managed"
	frametransport "github.com/Tangerg/frame/runtime/transport"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type installedPackages interface {
	Program(context.Context, plugin.Installation, plugin.Release) (managed.Program, error)
}

// Programs starts the packaged process of a backend unit whose binding still
// names the installation's current release and configuration.
type Programs struct {
	installations plugins.Store
	packages      installedPackages
}

func NewPrograms(installations plugins.Store, packages installedPackages) (*Programs, error) {
	if lo.IsNil(installations) || lo.IsNil(packages) {
		return nil, errors.New("backend: programs require installations and packages")
	}
	return &Programs{installations: installations, packages: packages}, nil
}

func (p *Programs) Program(ctx context.Context, binding framehost.UnitBinding) (managed.Program, error) {
	snapshot, err := currentSnapshot(ctx, p.installations, binding)
	if err != nil {
		return managed.Program{}, err
	}
	program, err := p.packages.Program(ctx, snapshot.Installation, snapshot.Selected)
	if err != nil {
		return managed.Program{}, err
	}
	program.CredentialRevision = binding.Configuration.String()
	// A contribution is a portable Point export whose metadata is null.
	program.Metadata = frametransport.ExportMetadata{}
	null, err := framevalue.EncodeJSON[any](nil)
	if err != nil {
		return managed.Program{}, err
	}
	for _, contribution := range snapshot.Selected.Declaration().Contributions {
		program.Metadata[contribution.ID.String()] = null
	}
	return program, nil
}

// currentSnapshot admits a unit of the installation's selected release under
// its current configuration.
func currentSnapshot(ctx context.Context, installations plugins.Store, binding framehost.UnitBinding) (plugin.Snapshot, error) {
	id, err := identity.ParseHostInstallation(binding.Source.InstallationID)
	if err != nil {
		return plugin.Snapshot{}, err
	}
	snapshot, found, err := installations.Get(ctx, id)
	if err != nil {
		return plugin.Snapshot{}, err
	}
	if !found || !snapshot.Installation.Enabled() || snapshot.Selected.Digest() != binding.Source.Release {
		return plugin.Snapshot{}, framehost.ErrStaleBinding
	}
	encoded, err := plugins.EncodeFrameworkConfiguration(snapshot.Installation.Snapshot())
	if err != nil || framevalue.Hash(encoded) != binding.Configuration {
		return plugin.Snapshot{}, errors.Join(framehost.ErrStaleBinding, err)
	}
	return snapshot, nil
}
