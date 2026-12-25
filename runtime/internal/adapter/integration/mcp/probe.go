package mcp

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/go-sdk/auth"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// An anonymous probe of an OAuth-protected server would always 401 even though the
// live connection is authorized, so the probe reuses the session's sign-in.
func (c *connections) probe(ctx context.Context, server mcpserver.Server) (mcpserver.ConnectionStatus, error) {
	c.mu.Lock()
	var oauth auth.OAuthHandler
	if current := c.find(server.ID()); current != nil {
		oauth = reusableOAuth(current.config, server, current.oauth)
	}
	c.mu.Unlock()
	return probe(ctx, server, oauth)
}

// probe connects to a server as its own connection would and ends the session
// again. An error means that the server was not asked.
func probe(ctx context.Context, cfg mcpserver.Server, oauth auth.OAuthHandler) (mcpserver.ConnectionStatus, error) {
	if _, installed := cfg.Source.Origin().Installation(); installed {
		return mcpserver.ConnectionStatus{}, errors.New("mcp: probe requires a user server candidate")
	}
	ctx, span := tracer.Start(ctx, "mcp.probe",
		trace.WithAttributes(telemetry.MCPServerKey.String(cfg.ID().String())))
	defer span.End()
	connecting, cancel := answering(ctx, cfg)
	defer cancel()

	status := mcpserver.ConnectionStatus{Server: cfg.ID(), State: mcpserver.ConnectionConnected}
	step := mcpserver.FailureConnection
	session, cleanupSession, err := dial(connecting, ctx, newClient(nil), cfg, oauth)
	if err == nil {
		defer func() {
			if err := retireSession(session, cleanupSession); err != nil {
				slog.ErrorContext(ctx, "mcp: probe session retirement failed", telemetry.MCPServer(cfg.ID().String()), telemetry.Error(err))
			}
		}()
		var tools []Executable
		tools, err = sourceTools(connecting, nil, cfg, session)
		step, status.ToolCount = mcpserver.FailureToolDiscovery, len(tools)
	}
	if err != nil {
		if canceled := frame.ContextError(ctx); canceled != nil {
			return mcpserver.ConnectionStatus{}, canceled
		}
		span.SetStatus(codes.Error, err.Error())
		status.State, status.Failure = failedAt(step, err)
	}
	return status, nil
}
