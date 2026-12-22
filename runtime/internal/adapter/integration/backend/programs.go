package backend

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/managed"
	frametransport "github.com/Tangerg/frame/runtime/transport"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type installedPackages interface {
	RetainedReceipt(context.Context, plugin.Snapshot, plugin.CommandBinding) (pluginsdk.Receipt, error)
	Program(context.Context, plugin.Installation, plugin.Release, mcpserver.ServerName) (managed.Program, error)
	Server(context.Context, plugin.Installation, plugin.Release, mcpserver.ServerName, plugins.Reach) (mcpserver.Server, bool, error)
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
	snapshot, server, err := currentSnapshot(ctx, p.installations, binding.Source, binding.Configuration, plugins.BackendServer)
	if err != nil {
		return managed.Program{}, err
	}
	program, err := p.packages.Program(ctx, snapshot.Installation, snapshot.Selected, server)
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
		if contribution.Server == server {
			program.Metadata[contribution.ID.String()] = null
		}
	}
	return program, nil
}

// currentSnapshot admits a unit of the installation's selected release under
// its current configuration.
func currentSnapshot(ctx context.Context, installations plugins.Store, source frame.UnitRef, configuration framevalue.Digest, server func(frame.UnitID) (mcpserver.ServerName, error)) (plugin.Snapshot, mcpserver.ServerName, error) {
	snapshot, name, err := enabledUnit(ctx, installations, source, server)
	if err != nil {
		return plugin.Snapshot{}, name, err
	}
	encoded, err := plugins.EncodeFrameworkConfiguration(snapshot.Installation.Snapshot())
	if err != nil || framevalue.Hash(encoded) != configuration {
		return plugin.Snapshot{}, name, errors.Join(framehost.ErrStaleBinding, err)
	}
	return snapshot, name, nil
}

func enabledUnit(ctx context.Context, installations plugins.Store, source frame.UnitRef, server func(frame.UnitID) (mcpserver.ServerName, error)) (plugin.Snapshot, mcpserver.ServerName, error) {
	id, err := identity.ParseHostInstallation(source.InstallationID)
	if err != nil {
		return plugin.Snapshot{}, mcpserver.ServerName{}, err
	}
	name, err := server(source.UnitID)
	if err != nil {
		return plugin.Snapshot{}, name, err
	}
	snapshot, found, err := installations.Get(ctx, id)
	if err != nil {
		return plugin.Snapshot{}, name, err
	}
	if !found || !snapshot.Installation.ServerEnabled(name) || snapshot.Selected.Digest() != source.Release {
		return plugin.Snapshot{}, name, framehost.ErrStaleBinding
	}
	return snapshot, name, nil
}
