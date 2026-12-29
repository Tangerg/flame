package mcp

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (c *connections) toolListChanged(_ context.Context, request *sdk.ToolListChangedRequest) {
	session := request.Session
	c.mu.Lock()
	defer c.mu.Unlock()
	owned := c.sessions[session]
	if c.closed || owned == nil || owned.close != nil || owned.toolChanges == nil {
		return
	}
	owned.catalogVersion++
	select {
	case owned.toolChanges <- struct{}{}:
	default:
	}
}

func (c *connections) watchToolChangesLocked(session *sdk.ClientSession, owned *ownedSession, config mcpserver.Server) {
	ctx, cancel := context.WithCancel(c.lifetime)
	owned.cancelTools = cancel
	c.observers.Add(1)
	go func() {
		defer c.observers.Done()
		defer cancel()
		c.watchToolChanges(ctx, session, owned, config)
	}()
}

func (c *connections) watchToolChanges(ctx context.Context, session *sdk.ClientSession, owned *ownedSession, config mcpserver.Server) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-owned.toolChanges:
		}
		c.mu.Lock()
		target, current := c.toolWatchTargetLocked(config.Name, session, owned)
		version := owned.catalogVersion
		refresh := current && version != target.verifiedCatalogVersion
		c.mu.Unlock()
		if !current {
			return
		}
		if !refresh {
			continue
		}
		tools, err := sourceTools(ctx, c, config, session)
		c.mu.Lock()
		target, current = c.toolWatchTargetLocked(config.Name, session, owned)
		if !current || ctx.Err() != nil {
			c.mu.Unlock()
			return
		}
		if owned.catalogVersion != version {
			c.mu.Unlock()
			continue
		}
		if err != nil {
			target.fail(err, mcpserver.FailureToolDiscovery)
			c.retireSessionLocked(session)
		} else {
			target.markConnected(session, tools, version)
		}
		c.publishToolsLocked(config.Name)
		c.mu.Unlock()
		if err != nil {
			return
		}
	}
}

func (c *connections) toolWatchTargetLocked(name mcpserver.Name, session *sdk.ClientSession, owned *ownedSession) (*server, bool) {
	target := c.findLocked(name)
	if c.closed || target == nil || target.session != session || c.sessions[session] != owned || owned.close != nil {
		return nil, false
	}
	return target, true
}
