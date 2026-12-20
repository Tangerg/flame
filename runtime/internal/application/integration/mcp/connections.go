package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

func (c *Coordinator) ReconnectServer(ctx context.Context, input DirectoryTarget, complete operation.Reply[Server]) error {
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	name := input.Server
	target, err := c.connectionTarget(write.requestCtx, input)
	if err != nil {
		return err
	}
	if name.Origin().Kind() == mcpserver.OriginUser {
		if err := c.connections.CheckLaunch(write.requestCtx, target); err != nil {
			return err
		}
	}
	if err := complete(write.requestCtx, func(context.Context) (Server, error) { return AcceptedServer(target), nil }); err != nil {
		return err
	}
	start := make(chan struct{})
	defer close(start)
	begin := func(ctx context.Context) (Attempt, error) {
		return c.realizer(name).BeginReconnect(ctx, target)
	}
	if err := c.dispatchConnection(write.ownerCtx, name, begin, start, nil); err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: accepted reconnect could not start", telemetry.MCPServer(name.String()), telemetry.Error(err))
		return nil
	}
	write.unlock()
	c.invalidations.Notify(invalidation.ForMCP(name))
	return nil
}

func (c *Coordinator) realizeServer(ctx context.Context, server mcpserver.Server, start <-chan struct{}) error {
	if !server.Enabled {
		return c.realizer(server.ID()).Detach(server.ID())
	}
	begin := func(ctx context.Context) (Attempt, error) {
		return c.realizer(server.ID()).EnsureConnection(ctx, server)
	}
	return c.dispatchConnection(ctx, server.ID(), begin, start, nil)
}

func (c *Coordinator) connectionTarget(ctx context.Context, input DirectoryTarget) (mcpserver.Server, error) {
	if ctx == nil {
		return mcpserver.Server{}, errors.New("mcp: connection context is required")
	}
	name := input.Server
	srv, ok, err := c.registry.Definition(ctx, name)
	if err != nil {
		return mcpserver.Server{}, fmt.Errorf("mcp: read MCP server %q: %w", name, err)
	}
	if !ok {
		return mcpserver.Server{}, ErrUnknownServer
	}
	if srv.Version() != input.Version {
		return mcpserver.Server{}, ErrDirectoryRevisionConflict
	}
	if !srv.Enabled {
		return mcpserver.Server{}, ErrServerDisabled
	}
	return srv, nil
}

type connectionOutcome uint8

const (
	connectionSucceeded connectionOutcome = iota + 1
	connectionFailed
	connectionCanceled
	connectionDenied
	connectionExpired
)

func (c *Coordinator) dispatchConnection(
	ctx context.Context,
	name mcpserver.ID,
	begin func(context.Context) (Attempt, error),
	start <-chan struct{},
	completed func(connectionOutcome),
) error {
	ownerCtx, releaseOwner, ok := c.tasks.Attach(ctx)
	if !ok {
		return errClosed
	}
	attempt, err := begin(ownerCtx)
	if err != nil || attempt == nil {
		releaseOwner()
		return err
	}
	if !c.tasks.StartLinked(ownerCtx, func(ctx context.Context) {
		defer releaseOwner()
		defer attempt.Close()
		outcome := connectionCanceled
		if completed != nil {
			defer func() { completed(outcome) }()
		}
		select {
		case <-ctx.Done():
			return
		case <-start:
		}
		err := attempt.Run()
		switch {
		case err == nil:
			outcome = connectionSucceeded
		case errors.Is(err, ErrAuthorizationDenied):
			outcome = connectionDenied
		case errors.Is(err, context.DeadlineExceeded):
			outcome = connectionExpired
		case errors.Is(err, context.Canceled), errors.Is(err, mcpserver.ErrOAuthSessionSuperseded):
			outcome = connectionCanceled
		default:
			outcome = connectionFailed
			slog.ErrorContext(ctx, "mcp: connection operation failed", telemetry.MCPServer(name.String()), telemetry.Error(err))
		}
		c.invalidations.Notify(invalidation.ForMCP(name))
	}) {
		attempt.Close()
		releaseOwner()
		return errClosed
	}
	return nil
}
