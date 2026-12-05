package mcp

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"iter"
	"sync/atomic"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

const CallbackPayloadBytes = 4 << 20

var callbackPayloadLimits = pluginmcp.CallbackLimits{MaxRequestBytes: CallbackPayloadBytes, MaxResponseBytes: CallbackPayloadBytes}

type Pool struct {
	externalDirectoryReady atomic.Bool
	registry               sourceRegistry
	inner                  *connections
	publish                invalidation.Publish
	callbacks              *pluginmcp.Callbacks
	installed              *Installed
}

var _ mcpapp.Connections = (*Pool)(nil)

func Open(
	ctx context.Context,
	lifetime context.Context,
	servers []mcpserver.Server,
	oauthSessions oauthSessionStore, registry sourceRegistry,
	callbacks *pluginmcp.Callbacks,
	publish invalidation.Publish,
	installed *Installed,
) (*Pool, error) {
	if lo.IsNil(registry) || installed == nil || publish == nil {
		return nil, errors.New("mcp connection: source registry and installed backends are required")
	}
	configs := make([]ServerConfig, 0, len(servers))
	for _, server := range servers {
		if server.Enabled && !server.OnDemand {
			configs = append(configs, ServerConfig{Server: server})
		}
	}
	pool := &Pool{registry: registry, publish: publish, callbacks: callbacks, installed: installed}
	inner, err := newConnections(ctx, lifetime, configs, oauthSessions, callbacks)
	if err != nil {
		return nil, err
	}
	if err := pluginmcp.RegisterClient(inner.client); err != nil {
		return nil, err
	}
	pool.inner = inner
	if err := inner.start(configs, pool.connectionLaunch); err != nil {
		return nil, err
	}
	return pool, nil
}

func (p *Pool) Statuses() []mcpserver.ConnectionStatus {
	return p.inner.statuses()
}

func (p *Pool) EnsureConnection(ctx context.Context, target mcpserver.Server) (mcpapp.Attempt, error) {
	if target.OnDemand {
		return nil, nil
	}
	attempt, err := p.inner.beginConnect(ctx, target, p.connectionLaunch, keepMatchingConnection)
	if err != nil || attempt == nil {
		return nil, err
	}
	return attempt, nil
}

func (p *Pool) BeginReconnect(ctx context.Context, target mcpserver.Server) (mcpapp.Attempt, error) {
	attempt, err := p.inner.beginConnect(ctx, target, p.connectionLaunch, replaceConnection)
	if err != nil {
		return nil, err
	}
	return attempt, nil
}

func (p *Pool) BeginAuthorize(ctx context.Context, name mcpserver.ID, recipient framevalue.Digest) (mcpapp.Attempt, error) {
	attempt, err := p.inner.beginAuthorize(ctx, name, recipient, p.connectionLaunch)
	if err != nil {
		return nil, err
	}
	return attempt, nil
}

func (p *Pool) Probe(ctx context.Context, server mcpserver.Server) error {
	return p.inner.probe(ctx, ServerConfig{Server: server})
}

func (p *Pool) connectionLaunch(ctx context.Context, name mcpserver.ID, original *installedObservation) (_ *launch, err error) {
	var backend *installedSession
	if _, installed := name.Origin().Installation(); installed {
		if original != nil {
			backend, err = original.acquire(ctx)
		} else {
			backend, err = p.installed.acquire(ctx, name)
		}
		if err != nil {
			return nil, err
		}
		defer func() {
			if err != nil {
				err = errors.Join(err, backend.close())
			}
		}()
	}
	server, found, err := p.registry.Dispatchable(ctx, name)
	if err != nil {
		return nil, err
	}
	if !found || !server.Enabled {
		if backend != nil {
			return nil, ErrUnavailable
		}
		if !found {
			return nil, errors.Join(errSourceWithdrawn, mcpapp.ErrUnknownServer)
		}
		return nil, errors.Join(errSourceWithdrawn, mcpapp.ErrServerDisabled)
	}
	return &launch{config: ServerConfig{Server: server}, managed: backend}, nil
}

func (p *Pool) Refuse(ctx context.Context, name mcpserver.ID, failure mcpserver.ConnectionFailure) error {
	return p.inner.refuse(ctx, name, failure)
}

func (p *Pool) Detach(name mcpserver.ID) error {
	return p.inner.detach(name)
}

func (p *Pool) SetToolSink(sink func([]toolcontract.Tool), prepare InstalledToolPreparation) error {
	if sink == nil || prepare == nil {
		return errors.New("mcp: tool sink and preparation are required")
	}
	p.inner.setToolSink(func(catalog []Executable, changed []mcpserver.ID) {
		sink(p.authorizedTools(catalog, prepare))
		if len(changed) > 0 {
			p.publish.Notify(invalidation.ForMCP(changed...))
		}
	})
	return nil
}

func (p *Pool) ConfirmExternalDirectory() { p.externalDirectoryReady.Store(true) }

func (p *Pool) BeginShutdown() {
	p.inner.beginShutdown()
}

func (p *Pool) Shutdown(ctx context.Context) error {
	return p.inner.shutdown(ctx)
}

func connectionError(id mcpserver.ID, err error) error {
	if _, installed := id.Origin().Installation(); installed && errors.Is(err, ErrUnavailable) && !errors.Is(err, plugin.ErrUnavailable) {
		return errors.Join(plugin.ErrUnavailable, err)
	}
	return err
}

func available(server mcpserver.Server, found bool, err error) (mcpserver.Server, error) {
	if err == nil && (!found || !server.Enabled) {
		err = ErrUnavailable
	}
	return server, err
}

func (p *Pool) BorrowSession(ctx context.Context, id mcpserver.ID) (_ *BorrowedSession, err error) {
	defer func() { err = connectionError(id, err) }()
	descriptor, err := available(p.registry.Dispatchable(ctx, id))
	if err != nil {
		return nil, err
	}
	session, err := p.awaitSession(ctx, descriptor)
	if err != nil {
		return nil, err
	}
	return p.inner.borrowSession(ctx, session)
}

func (p *Pool) AwaitInstallationActivation(ctx context.Context, id mcpserver.ID) (_ plugin.Activation, err error) {
	defer func() { err = connectionError(id, err) }()
	descriptor, err := available(p.registry.Definition(ctx, id))
	if err != nil {
		return plugin.Activation{}, err
	}
	session, err := p.awaitSession(ctx, descriptor)
	if err != nil {
		return plugin.Activation{}, err
	}
	return p.inner.activation(session)
}

func (p *Pool) awaitSession(ctx context.Context, descriptor mcpserver.Server) (*sdk.ClientSession, error) {
	if _, installed := descriptor.ID().Origin().Installation(); installed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		attempt, err := p.inner.beginConnect(p.inner.lifetime, descriptor, p.connectionLaunch, connectForUse)
		if err != nil {
			return nil, err
		}
		if attempt != nil {
			attempt.startExecution()
		}
	}
	return p.inner.waitSession(ctx, descriptor)
}

func (p *Pool) SessionActor(ctx context.Context, id mcpserver.ID, expected *sdk.ClientSession) (_ operation.Actor, err error) {
	defer func() { err = connectionError(id, err) }()
	borrowed, _ := ctx.Value(borrowContextKey{}).(*BorrowedSession)
	if borrowed == nil || borrowed.managed == nil || borrowed.session != expected || borrowed.ctx.Err() != nil || ctx.Err() != nil {
		return operation.Actor{}, ErrUnavailable
	}
	actor := borrowed.managed.projection.actor
	installation, managed := id.Origin().Installation()
	if !managed || actor.InstallationID() != installation || actor.Server() != id.Name() {
		return operation.Actor{}, ErrUnavailable
	}
	return actor, nil
}

func (p *Pool) OpenRPC(ctx context.Context, id mcpserver.ID, session *sdk.ClientSession, callbacks ...pluginmcp.Callback) (sdk.ParamsBase, func(), error) {
	actor, err := p.SessionActor(ctx, id, session)
	if err != nil {
		return sdk.ParamsBase{}, nil, err
	}
	if !actor.AllowsCallbacks() {
		return sdk.ParamsBase{}, func() {}, nil
	}
	ref, release, err := p.callbacks.OpenRPC(operation.WithActor(ctx, actor), session, callbackPayloadLimits, callbacks...)
	if err != nil {
		return sdk.ParamsBase{}, nil, err
	}
	metadata, err := pluginmcp.CallbackMetadata(ref)
	if err != nil {
		release()
		return sdk.ParamsBase{}, nil, err
	}
	return metadata, release, nil
}

func (p *Pool) toolHost(executable Executable) ToolHost {
	return func(ctx context.Context) (sdk.ParamsBase, func() error, error) {
		borrowed, err := executable.BorrowSession(ctx)
		if err != nil {
			return sdk.ParamsBase{}, nil, err
		}
		metadata, release, err := p.OpenRPC(borrowed.Context(), executable.SourceConfig().ID(), borrowed.Session())
		if err != nil {
			return sdk.ParamsBase{}, nil, errors.Join(err, borrowed.Close())
		}
		return metadata, func() error { release(); return borrowed.Close() }, nil
	}
}

func (p *Pool) Stream(ctx context.Context, id mcpserver.ID, session *sdk.ClientSession, binding *pluginmcp.Binding, command string, input framevalue.JSON, metadata sdk.ParamsBase) iter.Seq2[pluginmcp.StreamValue[jsontext.Value, jsontext.Value], error] {
	return func(yield func(pluginmcp.StreamValue[jsontext.Value, jsontext.Value], error) bool) {
		if _, err := p.SessionActor(ctx, id, session); err != nil {
			yield(pluginmcp.StreamValue[jsontext.Value, jsontext.Value]{}, err)
			return
		}
		for value, err := range binding.StreamWithMetadata(ctx, p.callbacks, callbackPayloadLimits, pluginmcp.CommandID(command), input, metadata) {
			if !yield(value, err) {
				return
			}
		}
	}
}

type ToolCall func(toolcontract.Invocation) (toolcontract.Result, error)

type ToolHost func(context.Context) (sdk.ParamsBase, func() error, error)

// On success the caller owns release even if final authority admission refuses
// dispatch; on failure preparation releases what it acquired.
type InstalledToolPreparation func(context.Context, Executable, ToolHost) (ToolCall, func() error, error)

func (p *Pool) OpenCallbacks(ctx context.Context, id mcpserver.ID, session *sdk.ClientSession, responseBytes int64, callbacks ...pluginmcp.Callback) (sdk.ParamsBase, func(), error) {
	actor, err := p.SessionActor(ctx, id, session)
	if err != nil {
		return sdk.ParamsBase{}, nil, err
	}
	if !actor.AllowsCallbacks() {
		return sdk.ParamsBase{}, nil, plugin.ErrInvalid
	}
	limits := pluginmcp.CallbackLimits{MaxRequestBytes: CallbackPayloadBytes, MaxResponseBytes: responseBytes}
	ref, closeGrant, err := p.callbacks.Open(ctx, session, limits, callbacks...)
	if err != nil {
		return sdk.ParamsBase{}, nil, err
	}
	metadata, err := pluginmcp.CallbackMetadata(ref)
	if err != nil {
		closeGrant()
		return sdk.ParamsBase{}, nil, err
	}
	return metadata, closeGrant, nil
}
