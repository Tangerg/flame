package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (p *Pool) Statuses() map[mcpserver.Name]mcpserver.ConnectionStatus {
	c := p.inner
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[mcpserver.Name]mcpserver.ConnectionStatus, len(c.servers))
	for _, configured := range c.servers {
		out[configured.name] = configured.status()
	}
	return out
}

func (p *Pool) Detach(name mcpserver.Name) error {
	c := p.inner
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errConnectionsClosed
	}
	if target := c.findLocked(name); target != nil {
		c.removeLocked(target)
	}
	return nil
}

// Selection changes withdraw one catalog. A reader must never see a
// partially retired connector.
func (p *Pool) DetachAll() error {
	c := p.inner
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errConnectionsClosed
	}
	if len(c.servers) == 0 {
		return nil
	}
	names := make([]mcpserver.Name, len(c.servers))
	for i, target := range c.servers {
		names[i] = target.name
		c.retireServerLocked(target)
	}
	c.servers = nil
	c.publishToolsLocked(names...)
	return nil
}

func (c *connections) removeLocked(target *server) {
	c.retireServerLocked(target)
	index := slices.Index(c.servers, target)
	c.servers = slices.Delete(c.servers, index, index+1)
	c.publishToolsLocked(target.name)
}

func (c *connections) retireServerLocked(target *server) {
	if target.attempt != nil {
		target.attempt.cancel()
		target.attempt = nil
	}
	c.retireSessionLocked(target.session)
}

func (c *connections) retireSessionLocked(session *sdk.ClientSession) *teardown {
	closing := c.beginSessionCloseLocked(session)
	if closing != nil {
		if c.retirements == nil {
			c.retirements = make(map[*teardown]struct{})
		}
		c.retirements[closing] = struct{}{}
	}
	return closing
}

// Network I/O stays outside this boundary so caller cancellation or another
// server's failure cannot become a false catalog.
func (c *connections) publishToolsLocked(changed ...mcpserver.Name) {
	if c.onTools == nil {
		return
	}
	var catalog []listedTool
	for _, configuredServer := range c.servers {
		if configuredServer.session != nil {
			catalog = append(catalog, configuredServer.tools...)
		}
	}
	c.onTools(catalog, changed)
}

func (c *connections) shutdown(ctx context.Context) error {
	if ctx == nil {
		return errors.New("mcp: shutdown context is required")
	}
	closing := c.beginShutdown()
	if err := completion.Wait(ctx, closing.done); err != nil {
		return err
	}
	return closing.err
}

func (c *connections) beginShutdown() *teardown {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		for _, configuredServer := range c.servers {
			if configuredServer.attempt != nil {
				configuredServer.attempt.cancel()
				configuredServer.attempt = nil
			}
		}
		c.servers = nil
		c.publishToolsLocked()
	}
	closing := c.shutdownState
	if closing == nil {
		closing = &teardown{done: make(chan struct{})}
		c.shutdownState = closing
		go c.closeAll(closing)
	}
	return closing
}

func (c *connections) closeAll(shutdown *teardown) {
	c.attempts.Wait()

	c.mu.Lock()
	sessions := make(map[*teardown]struct{}, len(c.sessions)+len(c.retirements))
	maps.Copy(sessions, c.retirements)
	for session := range c.sessions {
		sessions[c.beginSessionCloseLocked(session)] = struct{}{}
	}
	c.mu.Unlock()

	var errs []error
	for closing := range sessions {
		<-closing.done
		errs = append(errs, closing.err)
	}
	c.observers.Wait()

	c.mu.Lock()
	defer c.mu.Unlock()
	for closing := range sessions {
		delete(c.retirements, closing)
	}
	shutdown.err = errors.Join(errs...)
	close(shutdown.done)
}

func (c *connections) closeSession(ctx context.Context, session *sdk.ClientSession) error {
	if session == nil {
		return nil
	}
	if ctx == nil {
		return errors.New("mcp: session close context is required")
	}
	closing := c.beginSessionClose(session)
	if closing == nil {
		return nil
	}

	if err := completion.Wait(ctx, closing.done); err != nil {
		c.mu.Lock()
		select {
		case <-closing.done:
			c.mu.Unlock()
			return closing.err
		default:
			if c.retirements == nil {
				c.retirements = make(map[*teardown]struct{})
			}
			c.retirements[closing] = struct{}{}
		}
		c.mu.Unlock()
		return err
	}
	return closing.err
}

func (c *connections) beginSessionClose(session *sdk.ClientSession) *teardown {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.beginSessionCloseLocked(session)
}

func (c *connections) beginSessionCloseLocked(session *sdk.ClientSession) *teardown {
	owned := c.sessions[session]
	if owned == nil {
		return nil
	}
	closing := owned.close
	if closing == nil {
		closing = &teardown{done: make(chan struct{})}
		owned.close = closing
		if owned.cancelTools != nil {
			owned.cancelTools()
		}
		c.endQuestionsLocked(session)
		go c.closeSessionAttempt(session, owned, closing)
	}
	return closing
}

func closeOwnedSession(owned *ownedSession) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("mcp: session close panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	return owned.closeFn()
}

func (c *connections) closeSessionAttempt(
	session *sdk.ClientSession,
	owned *ownedSession,
	closing *teardown,
) {
	c.awaitCalls(session)
	err := closeOwnedSession(owned)
	if err != nil {
		slog.ErrorContext(c.lifetime, "mcp: session retirement failed", telemetry.Error(err))
	}
	c.mu.Lock()
	if current := c.sessions[session]; current == owned && current.close == closing {
		delete(c.sessions, session)
	}
	if err == nil {
		delete(c.retirements, closing)
	}
	closing.err = err
	close(closing.done)
	c.mu.Unlock()
}
