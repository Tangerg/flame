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

// Host is what a server may start on this machine, and the environment that its
// program finds beside its own settings.
type Host struct {
	Programs    []string
	Environment []string
}

// Pool connects the servers of the directory.
type Pool struct {
	activityMu     sync.Mutex
	activity       map[mcpserver.Name]serverActivity
	programs       []string
	directoryReady atomic.Bool
	directory      directory
	inner          *connections
	publish        invalidation.Publish
}

var _ mcpapp.Connections = (*Pool)(nil)

func Open(
	ctx context.Context,
	lifetime context.Context,
	oauthSessions oauthSessionStore, directory directory, host Host,
	publish invalidation.Publish,
) (*Pool, error) {
	if lo.IsNil(directory) || publish == nil {
		return nil, errors.New("mcp connection: server directory and invalidation publisher are required")
	}
	pool := &Pool{activity: make(map[mcpserver.Name]serverActivity), programs: host.Programs, directory: directory, publish: publish}
	inner, err := newConnections(ctx, lifetime, oauthSessions)
	if err != nil {
		return nil, err
	}
	inner.environment = host.Environment
	inner.authorizationReady = func(name mcpserver.Name) { publish.Notify(invalidation.ForMCP(name)) }
	pool.inner = inner
	return pool, nil
}

func (p *Pool) Statuses() []mcpserver.ConnectionStatus {
	return p.inner.statuses()
}

func (p *Pool) EnsureConnection(ctx context.Context, target mcpserver.Server) (mcpapp.Attempt, error) {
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

func (p *Pool) BeginAuthorize(ctx context.Context, name mcpserver.Name, grant mcpapp.AuthorizationGrant) (mcpapp.Attempt, error) {
	attempt, err := p.inner.beginAuthorize(ctx, name, grant, p.connectionLaunch)
	if err != nil {
		return nil, err
	}
	return attempt, nil
}

func (p *Pool) Probe(ctx context.Context, server mcpserver.Server) (mcpserver.ConnectionStatus, error) {
	if err := p.CheckLaunch(ctx, server); err != nil {
		return mcpserver.ConnectionStatus{}, err
	}
	return p.inner.probe(ctx, server)
}

func (p *Pool) connectionLaunch(ctx context.Context, name mcpserver.Name) (*launch, error) {
	server, found, err := p.directory.Get(ctx, name)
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

func (p *Pool) Refuse(ctx context.Context, name mcpserver.Name, failure mcpserver.ConnectionFailure) error {
	return p.inner.refuse(ctx, name, failure)
}

func (p *Pool) Detach(name mcpserver.Name) error {
	return p.inner.detach(name)
}

func (p *Pool) SetToolSink(sink func([]Tool) bool) error {
	if sink == nil {
		return errors.New("mcp: tool sink is required")
	}
	p.inner.setToolSink(func(catalog []listedTool, changed []mcpserver.Name) {
		if sink(p.tools(catalog)) {
			p.publish.Notify(invalidation.Notice{Resource: invalidation.Tools})
		}
		if len(changed) > 0 {
			p.publish.Notify(invalidation.ForMCP(changed...))
		}
	})
	return nil
}

// ConfirmDirectory reports that every enabled server of the directory has a
// connection or an attempt. The connector needs the plugins to recover first.
func (p *Pool) ConfirmDirectory() { p.directoryReady.Store(true) }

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
func (p *Pool) admit(name mcpserver.Name, remove bool) (func(), error) {
	p.activityMu.Lock()
	defer p.activityMu.Unlock()
	active := p.activity[name]
	if active.removing || remove && active.calls > 0 {
		return nil, mcpapp.ErrServerBusy
	}
	active.calls++
	active.removing = remove
	p.activity[name] = active
	return func() {
		p.activityMu.Lock()
		defer p.activityMu.Unlock()
		active := p.activity[name]
		active.calls--
		if active.calls == 0 {
			delete(p.activity, name)
		} else {
			p.activity[name] = active
		}
	}, nil
}

func (p *Pool) ReserveDeletion(name mcpserver.Name) (func(), error) { return p.admit(name, true) }

func (p *Pool) AuthorizationURL(ctx context.Context, name mcpserver.Name, id mcpapp.AuthorizationAttemptID) string {
	c := p.inner
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.findLocked(name)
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
