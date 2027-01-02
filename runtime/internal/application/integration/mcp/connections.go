package mcp

import (
	"context"
	"errors"
	"log/slog"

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
	if err := c.connections.BeginReconnect(write.ownerCtx, target, write.published); err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: accepted reconnect could not start", telemetry.MCPServer(target.Name.String()), telemetry.Error(err))
	}
	return nil
}

func (c *Coordinator) realizeServer(write *mutationScope, server mcpserver.Server) error {
	if !server.Enabled {
		return c.connections.Detach(server.Name)
	}
	return c.connections.EnsureConnection(write.ownerCtx, server, write.published)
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
