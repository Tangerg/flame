package main

import (
	"context"
	"log/slog"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Agent updates commit outside any invocation, so session views learn of them
// through plugins.dataChanged.
func (c *connector) announceChanges(ctx context.Context, setup backend.Setup, contribution string) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.changed:
			call, err := setup.Background(ctx)
			if err == nil {
				err = setup.Runtime.NotifyPluginChange(call, protocol.PluginChangeNotice{Contribution: contribution}, protocol.CallOptions{})
			}
			if err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "acp: announce session change", "error", err)
			}
		}
	}
}
