package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func main() { backend.Main(newUnit) }

func newUnit(directory string) (backend.Unit, error) {
	methods, err := contract.NewMethods()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contract.Export: methods.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(directory, "console.db"))
			if err != nil {
				return backend.Prepared{}, err
			}
			lifetime := setup.Lifetime.Context()
			source := setup.Source(contract.Export, methods.Capability)
			console := newConsole(lifetime, directory, os.Getenv("FLAME_WORKSPACE_CONSOLE_CHROME"), db, func() {
				if lifetime.Err() != nil {
					return
				}
				if err := setup.Announce(lifetime, source); err != nil && lifetime.Err() == nil {
					slog.WarnContext(lifetime, "workspace console: announce the terminals", "error", err)
				}
			})
			if err := setup.Cleanup("workspace console", console.close); err != nil {
				return backend.Prepared{}, err
			}
			tools, toolsErr := console.tools()
			channel, channelErr := methods.Channel.ImplementQuery(func(ctx context.Context, request contract.ChannelRequest) (contract.ChannelAddress, error) {
				if !fromHuman(ctx) {
					return contract.ChannelAddress{}, refused("a human must open the workspace surface")
				}
				return console.prepare(ctx, setup.Runtime, request)
			})
			opening, openingErr := methods.Open.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, request contract.OpenRequest) (contract.OpenResult, error) {
				return perform(ctx, db, invocation, func(ctx context.Context) (contract.OpenResult, error) {
					if !fromHuman(ctx) {
						return contract.OpenResult{}, refused("a human must open this terminal")
					}
					return console.open(ctx, setup.Runtime, request)
				})
			})
			terminals, terminalsErr := methods.Terminals.ImplementQuery(func(_ context.Context, request contract.TerminalsRequest) (contract.TerminalList, error) {
				return console.list(request.SessionID), nil
			})
			closing, closingErr := methods.Close.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, request contract.CloseRequest) (contract.CloseResult, error) {
				return perform(ctx, db, invocation, func(ctx context.Context) (contract.CloseResult, error) {
					if !fromHuman(ctx) {
						return contract.CloseResult{}, refused("a human must close this terminal")
					}
					closed := contract.CloseResult{Terminal: request.Terminal}
					if t := console.find(request.Terminal); t != nil && request.Idle && t.busy() {
						closed.Busy = true
						return closed, nil
					}
					return closed, console.end(request.Terminal)
				})
			})
			if err := errors.Join(toolsErr, channelErr, openingErr, terminalsErr, closingErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contract.Export: {channel, opening, terminals, closing}},
				Receipts:      pluginstorage.Receipts(db),
				ToolSummary:   toolSummary,
				Tools:         tools,
				Activate:      func(context.Context) error { return console.followSessions(setup) },
			}, nil
		},
	}, nil
}

func fromHuman(ctx context.Context) bool {
	invocation, found := framecall.InvocationFrom(ctx)
	return found && invocation.Origin == extension.Human
}
