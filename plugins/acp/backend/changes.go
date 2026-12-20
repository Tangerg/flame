package main

import (
	"context"
	"crypto/rand"
	"log/slog"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Agent updates commit outside any invocation, so session views learn of them
// through host.invalidate.
func (c *connector) announceChanges(ctx context.Context, setup backend.Setup, source protocol.Source) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.changed:
			call, err := setup.Background(ctx)
			if err == nil {
				err = setup.Runtime.InvalidateContribution(call, protocol.InvalidateContributionRequest{Source: source}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
			}
			if err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "acp: announce session change", "error", err)
			}
		}
	}
}
