package mcp

import (
	"context"
	"errors"
	"sync/atomic"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

// Pool realizes external MCP servers. Installed backends are realized by
// their own owner.
type Pool struct {
	externalDirectoryReady atomic.Bool
	registry               sourceRegistry
	inner                  *connections
	publish                invalidation.Publish
}

var _ mcpapp.Connections = (*Pool)(nil)

func Open(
	ctx context.Context,
	lifetime context.Context,
	servers []mcpserver.Server,
	oauthSessions oauthSessionStore, registry sourceRegistry,
	publish invalidation.Publish,
) (*Pool, error) {
	if lo.IsNil(registry) || publish == nil {
		return nil, errors.New("mcp connection: source registry and invalidation publisher are required")
	}
	startup := make([]mcpserver.Server, 0, len(servers))
	for _, server := range servers {
		if _, installed := server.Source.Origin().Installation(); !installed && server.Enabled && !server.OnDemand {
			startup = append(startup, server)
		}
	}
	pool := &Pool{registry: registry, publish: publish}
	inner, err := newConnections(ctx, lifetime, startup, oauthSessions)
	if err != nil {
		return nil, err
	}
	pool.inner = inner
	if err := inner.start(startup, pool.connectionLaunch); err != nil {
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
	return p.inner.probe(ctx, server)
}

func (p *Pool) connectionLaunch(ctx context.Context, name mcpserver.ID) (*launch, error) {
	server, found, err := p.registry.Dispatchable(ctx, name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.Join(errSourceWithdrawn, mcpapp.ErrUnknownServer)
	}
	if !server.Enabled {
		return nil, errors.Join(errSourceWithdrawn, mcpapp.ErrServerDisabled)
	}
	return &launch{server: server}, nil
}

func (p *Pool) Refuse(ctx context.Context, name mcpserver.ID, failure mcpserver.ConnectionFailure) error {
	return p.inner.refuse(ctx, name, failure)
}

func (p *Pool) Detach(name mcpserver.ID) error {
	return p.inner.detach(name)
}

func (p *Pool) SetToolSink(sink func([]Tool)) error {
	if sink == nil {
		return errors.New("mcp: tool sink is required")
	}
	p.inner.setToolSink(func(catalog []Executable, changed []mcpserver.ID) {
		sink(p.authorizedTools(catalog))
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
