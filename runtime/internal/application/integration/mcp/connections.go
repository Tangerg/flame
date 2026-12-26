package mcp

import (
	"context"
	"errors"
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
	target, err := c.connectionTarget(write.requestCtx, input)
	if err != nil {
		return err
	}
	if err := c.connections.CheckLaunch(write.requestCtx, target); err != nil {
		return err
	}
	if err := complete(write.requestCtx, func(context.Context) (Server, error) { return AcceptedServer(target), nil }); err != nil {
		return err
	}
	start := make(chan struct{})
	defer close(start)
	begin := func(ctx context.Context) (Attempt, error) {
		return c.connections.BeginReconnect(ctx, target)
	}
	if err := c.dispatchConnection(write.ownerCtx, target.Name, begin, start, nil); err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: accepted reconnect could not start", telemetry.MCPServer(target.Name.String()), telemetry.Error(err))
		return nil
	}
	write.unlock()
	c.invalidations.Notify(invalidation.ForMCP(target.Name))
	return nil
}

func (c *Coordinator) realizeServer(ctx context.Context, server mcpserver.Server, start <-chan struct{}) error {
	if !server.Enabled {
		return c.connections.Detach(server.Name)
	}
	begin := func(ctx context.Context) (Attempt, error) {
		return c.connections.EnsureConnection(ctx, server)
	}
	return c.dispatchConnection(ctx, server.Name, begin, start, nil)
}

func (c *Coordinator) connectionTarget(ctx context.Context, input DirectoryTarget) (mcpserver.Server, error) {
	if ctx == nil {
		return mcpserver.Server{}, errors.New("mcp: connection context is required")
	}
	srv, err := c.directoryServer(ctx, input)
	if err != nil {
		return mcpserver.Server{}, err
	}
	if !srv.Enabled {
		return mcpserver.Server{}, ErrServerDisabled
	}
	return srv, nil
}

func (c *Coordinator) dispatchConnection(
	ctx context.Context,
	name mcpserver.Name,
	begin func(context.Context) (Attempt, error),
	start <-chan struct{},
	completed func(error),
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
		end := context.Canceled
		if completed != nil {
			defer func() { completed(end) }()
		}
		select {
		case <-ctx.Done():
			return
		case <-start:
		}
		end = attempt.Run()
		c.invalidations.Notify(invalidation.ForMCP(name))
	}) {
		attempt.Close()
		releaseOwner()
		return errClosed
	}
	return nil
}
