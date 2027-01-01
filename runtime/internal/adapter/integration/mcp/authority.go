package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// directory holds the servers that the user connected.
type directory interface {
	Get(context.Context, mcpserver.Name) (mcpserver.Server, bool, error)
}

// Tool is one Tool that a server listed. It keeps the connection that did,
// including across model aliases, and calls it while the directory still names
// that connection.
type Tool struct {
	source listedTool
	pool   *Pool
}

func (t Tool) Definition() toolcontract.Definition { return t.source.Definition() }
func (t Tool) Identity() tool.Identity             { return t.source.identity }
func (t Tool) SourceTitle() string                 { return t.source.server.Name.String() }
func (t Tool) SourceSummary() string               { return t.source.instructions }

func (t Tool) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	if continued, answered := invocation.Continuation(); answered {
		return t.source.continueCall(ctx, invocation.IdempotencyKey(), continued)
	}
	release, err := t.pool.admit(t.source.server.Name, false)
	if err != nil {
		return toolcontract.Result{}, rejected("source is being removed")
	}
	defer release()
	if err := t.verifySource(ctx); err != nil {
		return toolcontract.Result{}, err
	}
	if !t.pool.inner.admits(t.source, invocation) {
		return toolcontract.Result{}, rejected("the captured tool is unavailable from its original connection")
	}
	return t.source.Call(ctx, invocation)
}

func (t Tool) verifySource(ctx context.Context) error {
	current, found, err := t.pool.directory.Get(ctx, t.source.server.Name)
	if err != nil {
		return fmt.Errorf("current source authority could not be verified: %w", err)
	}
	if !found || !current.Enabled {
		return rejected("source authority is no longer admitted")
	}
	if err := current.Validate(); err != nil {
		return fmt.Errorf("current source configuration could not be verified: %w", err)
	}
	if !t.source.server.SameConnection(current) {
		return rejected("source configuration is no longer current")
	}
	return nil
}

func rejected(reason string) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindRejected, errors.New(reason))
}

func (p *Pool) tools(catalog []listedTool) []Tool {
	result := make([]Tool, 0, len(catalog))
	for _, listed := range catalog {
		result = append(result, Tool{source: listed, pool: p})
	}
	return result
}

// ServerTools lists the Tools of a server while it has this authority. It fails
// with a NotConnectedError while the server is not connected.
func (p *Pool) ServerTools(ctx context.Context, name mcpserver.Name, authority framevalue.Digest) ([]Tool, error) {
	if !p.directoryReady.Load() {
		return nil, &mcpserver.NotConnectedError{Server: name}
	}
	server, found, err := p.directory.Get(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("mcp: read server %s: %w", name, err)
	}
	if !found || !server.Enabled || server.AuthorityFingerprint() != authority {
		return nil, fmt.Errorf("%w: the server %s was replaced, turned off or removed", tool.ErrWithdrawn, name)
	}
	catalog, err := p.inner.catalogOf(ctx, server)
	if err != nil {
		return nil, err
	}
	return p.tools(catalog), nil
}

func (c *connections) catalogOf(ctx context.Context, server mcpserver.Server) ([]listedTool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.cancellationErr(ctx); err != nil {
		return nil, err
	}
	if c.closed {
		return nil, errConnectionsClosed
	}
	current := c.verifiedCatalogLocked(server.Name)
	// An admitted empty catalog proves absence. A failed attempt never observed the tools.
	if current == nil || !current.config.SameConnection(server) {
		return nil, &mcpserver.NotConnectedError{Server: server.Name}
	}
	return slices.Clone(current.tools), nil
}
