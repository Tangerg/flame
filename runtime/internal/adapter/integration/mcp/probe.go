package mcp

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"

	"github.com/Tangerg/go-sdk/auth"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

// An anonymous probe of an OAuth-protected server would always 401 even though the
// live connection is authorized, so the probe reuses the session's sign-in.
func (c *connections) probe(ctx context.Context, server mcpserver.Server) error {
	c.mu.Lock()
	var oauth auth.OAuthHandler
	if current := c.find(server.ID()); current != nil {
		oauth = reusableOAuth(current.config, server, current.oauth)
	}
	c.mu.Unlock()
	return probe(ctx, server, oauth)
}

func probe(ctx context.Context, cfg mcpserver.Server, oauth auth.OAuthHandler) (err error) {
	if _, installed := cfg.Source.Origin().Installation(); installed {
		return errors.New("mcp: probe requires a user server candidate")
	}
	ctx, span := tracer.Start(ctx, "mcp.probe",
		trace.WithAttributes(telemetry.MCPServerKey.String(cfg.ID().String())))
	defer span.End()

	client := sdk.NewClient(clientImplementation(), nil)
	session, cleanupSession, err := dial(ctx, ctx, client, cfg, oauth, cfg.HandshakeSeconds.Duration())
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	defer func() {
		if closeErr := errors.Join(session.Close(), cleanupSession()); closeErr != nil {
			span.RecordError(closeErr)
			err = errors.Join(err, closeErr)
		}
	}()
	if _, err := sourceTools(ctx, nil, cfg, session); err != nil {
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}
