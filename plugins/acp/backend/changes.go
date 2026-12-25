package main

import (
	"context"
	"crypto/rand"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// followChanges stores what agents report and announces every change to the
// session views. An agent writes word by word, faster than either.
func (c *connector) followChanges(ctx context.Context, setup backend.Setup, source protocol.Source) {
	const pause = 100 * time.Millisecond
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.changed:
		}
		c.mu.Lock()
		c.saveReports(ctx)
		c.mu.Unlock()
		if err := announce(ctx, setup, source); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "acp: announce session change", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

func announce(ctx context.Context, setup backend.Setup, source protocol.Source) error {
	if setup.Runtime == nil {
		return nil
	}
	call, err := setup.Background(ctx)
	if err != nil {
		return err
	}
	return setup.Runtime.InvalidateContribution(call, protocol.InvalidateContributionRequest{Source: source}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
}
