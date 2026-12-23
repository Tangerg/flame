package mcp

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"

	"github.com/samber/lo"
)

// Pool realizes external MCP servers. Installed backends are realized by
// their own owner.
type Pool struct {
	activityMu             sync.Mutex
	activity               map[mcpserver.ID]serverActivity
	programs               []string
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
	oauthSessions oauthSessionStore, registry sourceRegistry, programs []string,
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
	pool := &Pool{activity: make(map[mcpserver.ID]serverActivity), programs: programs, registry: registry, publish: publish}
	inner, err := newConnections(ctx, lifetime, startup, oauthSessions)
	if err != nil {
		return nil, err
	}
	inner.authorizationReady = func(id mcpserver.ID) { publish.Notify(invalidation.ForMCP(id)) }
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

func (p *Pool) BeginAuthorize(ctx context.Context, name mcpserver.ID, grant mcpapp.AuthorizationGrant) (mcpapp.Attempt, error) {
	attempt, err := p.inner.beginAuthorize(ctx, name, grant, p.connectionLaunch)
	if err != nil {
		return nil, err
	}
	return attempt, nil
}

func (p *Pool) Probe(ctx context.Context, server mcpserver.Server) error {
	if err := p.CheckLaunch(ctx, server); err != nil {
		return err
	}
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
	if err := p.CheckLaunch(ctx, server); err != nil {
		return nil, err
	}
	return &launch{server: server}, nil
}

func (p *Pool) Refuse(ctx context.Context, name mcpserver.ID, failure mcpserver.ConnectionFailure) error {
	return p.inner.refuse(ctx, name, failure)
}

func (p *Pool) Detach(name mcpserver.ID) error {
	return p.inner.detach(name)
}

func (p *Pool) SetToolSink(sink func([]Tool) bool) error {
	if sink == nil {
		return errors.New("mcp: tool sink is required")
	}
	p.inner.setToolSink(func(catalog []Executable, changed []mcpserver.ID) {
		if sink(p.authorizedTools(catalog)) {
			p.publish.Notify(invalidation.Notice{Resource: invalidation.Tools})
		}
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

type serverActivity struct {
	calls    int
	removing bool
}

// The admission spans source verification through the last result. In
// particular, a delete cannot slip between verification and dispatch.
func (p *Pool) admit(id mcpserver.ID, remove bool) (func(), error) {
	p.activityMu.Lock()
	defer p.activityMu.Unlock()
	active := p.activity[id]
	if active.removing || remove && active.calls > 0 {
		return nil, mcpapp.ErrServerBusy
	}
	active.calls++
	active.removing = remove
	p.activity[id] = active
	return func() {
		p.activityMu.Lock()
		defer p.activityMu.Unlock()
		active := p.activity[id]
		active.calls--
		if active.calls == 0 {
			delete(p.activity, id)
		} else {
			p.activity[id] = active
		}
	}, nil
}

func (p *Pool) ReserveDeletion(id mcpserver.ID) (func(), error) { return p.admit(id, true) }

func (p *Pool) AuthorizationURL(ctx context.Context, name mcpserver.ID, id mcpapp.AuthorizationAttemptID) string {
	c := p.inner
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.find(name)
	if current == nil || current.attempt == nil || current.attempt.flow == nil {
		return ""
	}
	attempt := current.attempt
	grant := attempt.plan.authorization
	if grant.ID != id || grant.Owner != operation.ScopedKey(ctx, "mcp-authorization") || !time.Now().Before(grant.ExpiresAt) || attempt.ctx.Err() != nil {
		return ""
	}
	return attempt.flow.address()
}
