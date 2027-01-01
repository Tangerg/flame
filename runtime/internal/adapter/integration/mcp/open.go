package mcp

import (
	"context"
	"errors"

	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/samber/lo"
	"go.opentelemetry.io/otel"
)

var tracer = otel.Tracer("github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp")

func newConnections(ctx, lifetime context.Context, oauthSessions oauthSessionStore) (*connections, error) {
	if lo.IsNil(ctx) {
		return nil, errors.New("mcp: startup context is required")
	}
	if lo.IsNil(lifetime) {
		return nil, errors.New("mcp: lifetime is required")
	}
	if lo.IsNil(oauthSessions) {
		return nil, errors.New("mcp: oauth session store is required")
	}
	c := &connections{lifetime: lifetime, oauthSessions: oauthSessions,
		sessions: make(map[*sdk.ClientSession]*ownedSession),
		calls:    make(map[*openCall]struct{}), readings: make(map[*sdk.ClientSession]int)}
	c.client = newClient(c.toolListChanged, c.elicit)
	if err := c.cancellationErr(ctx); err != nil {
		return nil, err
	}
	return c, nil
}
