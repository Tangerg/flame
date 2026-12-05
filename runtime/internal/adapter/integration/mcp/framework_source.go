package mcp

import (
	"context"
	"errors"
	"sync"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/sdk/go/host"
	"github.com/Tangerg/frame/sdk/go/managed"
	"github.com/Tangerg/frame/sdk/go/process"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/samber/lo"
)

type installedPackages interface {
	Program(context.Context, plugin.Installation, plugin.Release, mcpserver.ServerName) (managed.Program, error)
	Server(context.Context, plugin.Installation, plugin.Release, mcpserver.ServerName, plugins.Reach) (mcpserver.Server, bool, error)
}

type invocationRestorer interface {
	RestoreInvocation(context.Context, framecall.Invocation) (context.Context, error)
}

type ProcessSource struct {
	installations plugins.Store
	packages      installedPackages
	callbacks     *pluginmcp.Callbacks
	commands      invocationRestorer
	mu            sync.Mutex
	projections   map[string]processProjection
}

type processProjection struct {
	source      framehost.UnitRef
	session     *sdk.ClientSession
	actor       operation.Actor
	fingerprint framevalue.Digest
}

func NewProcessSource(installations plugins.Store, packages installedPackages, callbacks *pluginmcp.Callbacks, commands invocationRestorer) (*ProcessSource, error) {
	if lo.IsNil(installations) || lo.IsNil(packages) || callbacks == nil || lo.IsNil(commands) {
		return nil, errors.New("mcp: installed process source requires original stores, packages, callbacks and invocation owner")
	}
	return &ProcessSource{installations: installations, packages: packages, callbacks: callbacks, commands: commands, projections: map[string]processProjection{}}, nil
}

func (s *ProcessSource) snapshot(ctx context.Context, binding framehost.UnitBinding) (plugin.Snapshot, mcpserver.ServerName, error) {
	id, err := identity.ParseHostInstallation(binding.Source.InstallationID)
	if err != nil {
		return plugin.Snapshot{}, mcpserver.ServerName{}, err
	}
	server, err := plugins.BackendServer(binding.Source.UnitID)
	if err != nil {
		return plugin.Snapshot{}, server, err
	}
	snapshot, found, err := s.installations.Get(ctx, id)
	if err != nil {
		return plugin.Snapshot{}, server, err
	}
	if !found || !snapshot.Installation.ServerEnabled(server) || snapshot.Selected.Digest() != binding.Source.Release {
		return plugin.Snapshot{}, server, framehost.ErrStaleBinding
	}
	configuration, err := plugins.EncodeFrameworkConfiguration(snapshot.Installation.Snapshot())
	if err != nil || framevalue.Hash(configuration) != binding.Configuration {
		return plugin.Snapshot{}, server, errors.Join(framehost.ErrStaleBinding, err)
	}
	return snapshot, server, nil
}

func (s *ProcessSource) Program(ctx context.Context, binding framehost.UnitBinding) (program managed.Program, err error) {
	snapshot, server, err := s.snapshot(ctx, binding)
	if err != nil {
		return program, err
	}
	program, err = s.packages.Program(ctx, snapshot.Installation, snapshot.Selected, server)
	if err != nil {
		return program, err
	}
	program.CredentialRevision = binding.Configuration.String()
	program.Metadata = process.ExportMetadata{}
	for _, contribution := range snapshot.Selected.Declaration().Contributions {
		if contribution.Server == server {
			contract, err := plugincontract.ParseCapability(contribution.Contract.Bytes())
			if err != nil {
				return program, err
			}
			metadata, err := framevalue.EncodeJSON(processExport{Name: contribution.Export, Contract: contract.Descriptor()})
			if err != nil {
				return program, err
			}
			program.Metadata[contribution.ID.String()] = metadata
		}
	}
	return program, nil
}

func (s *ProcessSource) Configure(ctx context.Context, setup framehost.Setup, session *sdk.ClientSession) ([]pluginmcp.SetupContribution, sdk.ParamsBase, error) {
	snapshot, serverName, err := s.snapshot(ctx, setup.Binding())
	if err != nil {
		return nil, sdk.ParamsBase{}, err
	}
	server, found, err := s.packages.Server(ctx, snapshot.Installation, snapshot.Selected, serverName, plugins.Declared)
	if err != nil {
		return nil, sdk.ParamsBase{}, err
	}
	if !found {
		return nil, sdk.ParamsBase{}, plugin.ErrUnavailable
	}
	release, authority, managed := server.Source.Release()
	if !managed {
		return nil, sdk.ParamsBase{}, plugin.ErrInvalid
	}
	actor, err := operation.NewActor(snapshot.Installation.ID().String(), release.String(), authority.String(), serverName.String())
	if err != nil {
		return nil, sdk.ParamsBase{}, err
	}
	if snapshot.Selected.Declaration().Isolated {
		actor = actor.WithoutCallbacks()
	}
	bindings, err := plugins.ProjectRequiredBindings(ctx, s.installations, snapshot, serverName, setup.Snapshot())
	if err != nil {
		return nil, sdk.ParamsBase{}, err
	}
	requirements := bindings.Snapshot()
	contributions := []pluginmcp.SetupContribution{}
	actor = actor.WithBindings(bindings)
	for _, contribution := range snapshot.Selected.Declaration().Contributions {
		if contribution.Server != serverName {
			continue
		}
		value, err := setupContribution(contribution, snapshot.Installation.ID(), requirements)
		if err != nil {
			return nil, sdk.ParamsBase{}, err
		}
		contributions = append(contributions, value)
		if contribution.Background {
			actor = actor.WithBackgroundGrant(contribution.ID)
		}
	}
	if err := s.admitProcess(setup, session, actor, server); err != nil {
		return nil, sdk.ParamsBase{}, err
	}
	if !actor.AllowsCallbacks() || (!actor.AllowsBackground() && len(requirements) == 0) {
		return contributions, sdk.ParamsBase{}, nil
	}
	reference, err := s.grantCallbacks(ctx, setup, session, actor)
	if err != nil {
		return nil, sdk.ParamsBase{}, err
	}
	metadata, err := pluginmcp.CallbackMetadata(reference)
	return contributions, metadata, err
}

func setupContribution(contribution plugin.Contribution, installation identity.InstallationID, requirements []plugin.ResolvedRequirement) (pluginmcp.SetupContribution, error) {
	value := pluginmcp.SetupContribution{ID: contribution.ID.String(), Export: contribution.Export, Requires: []pluginmcp.SetupDependency{}}
	if contribution.Background {
		value.Background = &framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()}
	}
	for _, required := range requirements {
		if required.Contribution != contribution.ID {
			continue
		}
		contract, err := plugincontract.ParseCapability(required.Contract.Bytes())
		if err != nil {
			return pluginmcp.SetupContribution{}, err
		}
		dependency := pluginmcp.SetupDependency{ID: required.ID.String(), Contract: contract.Descriptor(), Optional: required.Optional, Bindings: []pluginmcp.SetupBinding{}}
		for _, binding := range required.Bindings {
			dependency.Bindings = append(dependency.Bindings, pluginmcp.SetupBinding{InstallationID: binding.Provider.InstallationID.String(), Digest: binding.Provider.Digest.String(), Contribution: binding.Contribution.String(), Contract: contract.Descriptor()})
		}
		value.Requires = append(value.Requires, dependency)
	}
	return value, nil
}

func (s *ProcessSource) admitProcess(setup framehost.Setup, session *sdk.ClientSession, actor operation.Actor, server mcpserver.Server) error {
	s.mu.Lock()
	s.projections[setup.InstanceID()] = processProjection{source: setup.Binding().Source, session: session, actor: actor, fingerprint: server.AuthorityFingerprint()}
	s.mu.Unlock()
	releaseAuthority := func() error {
		s.mu.Lock()
		delete(s.projections, setup.InstanceID())
		s.mu.Unlock()
		return nil
	}
	if _, err := setup.Cleanup("Flame process authority", releaseAuthority); err != nil {
		return errors.Join(err, releaseAuthority())
	}
	if err := s.callbacks.AdmitSession(session); err != nil {
		return err
	}
	if _, err := setup.Cleanup("Flame callback session", func() error { s.callbacks.RevokeSession(session); return nil }); err != nil {
		s.callbacks.RevokeSession(session)
		return err
	}
	return nil
}

func (s *ProcessSource) grantCallbacks(ctx context.Context, setup framehost.Setup, session *sdk.ClientSession, actor operation.Actor) (pluginmcp.CallbackRef, error) {
	if err := s.callbacks.WaitRPC(ctx); err != nil {
		return pluginmcp.CallbackRef{}, err
	}
	calling := operation.WithActor(setup.Lifetime().Context(), actor)
	var reference pluginmcp.CallbackRef
	var closeRPC func()
	var err error
	if actor.AllowsBackground() {
		reference, closeRPC, err = s.callbacks.OpenRPCWithInvocation(calling, session, callbackPayloadLimits, func(ctx context.Context, invocation framecall.Invocation) (context.Context, error) {
			ctx, err := s.commands.RestoreInvocation(ctx, invocation)
			if err != nil {
				return nil, err
			}
			return pluginmcp.WithInvocation(ctx, invocation)
		})
	} else {
		reference, closeRPC, err = s.callbacks.OpenRPC(calling, session, callbackPayloadLimits)
	}
	if err != nil {
		return pluginmcp.CallbackRef{}, err
	}
	if _, err := setup.Cleanup("Flame process callback grant", func() error { closeRPC(); return nil }); err != nil {
		closeRPC()
		return pluginmcp.CallbackRef{}, err
	}
	return reference, nil
}
