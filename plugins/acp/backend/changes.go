package main

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/Tangerg/flame/plugins/acp/internal/contract"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Agent updates commit outside any invocation, so session views learn of them
// through plugins.dataChanged.
func (c *connector) setup(ctx context.Context, setup pluginmcp.Setup) (io.Closer, error) {
	for _, entry := range setup.Contributions() {
		if entry.Export != contract.Export || entry.Background == nil {
			continue
		}
		ref, err := pluginmcp.CallbackFromContext(ctx)
		if err != nil {
			return nil, err
		}
		host, err := runtimeclient.ConnectCallback(ctx, ref)
		if err != nil {
			return nil, err
		}
		notifier, err := pluginmcp.NewBackground(ctx, pluginmcp.BackgroundConfig{
			Run:     func(ctx context.Context) { c.announceChanges(ctx, host, entry.ID) },
			Release: host.Close,
		})
		if err != nil {
			return nil, errors.Join(err, host.Close())
		}
		return notifier, nil
	}
	return nil, nil
}

func (c *connector) announceChanges(ctx context.Context, host *runtimeclient.Client, contribution string) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.changed:
			if err := host.NotifyPluginChange(ctx, protocol.PluginChangeNotice{Contribution: contribution}, protocol.CallOptions{}); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "acp: announce session change", "error", err)
			}
		}
	}
}
