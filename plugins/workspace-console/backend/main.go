package main

import (
	"context"
	"os"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

const toolSummary = "Read a live terminal or browser page the user shared from the Dock."

const (
	readTerminalDescription = "Read recent output from the Dock terminal the user shared.\n\n" +
		"Use the reference in the user's message. If sharing ended, ask the user to share the terminal again. The output can contain terminal control sequences. Use shell to run your own commands."

	readBrowserPageDescription = "View the URL, title and document text of the browser page the user shared in the Dock.\n\n" +
		"Use the reference in the user's message to inspect the shared tab, including pages that require sign-in. If sharing ended, ask the user to share it again. Only the first 12,000 characters of rendered body text are returned, including text outside the viewport."
)

func newUnit(directory string) (backend.Unit, error) {
	method, err := contract.ChannelMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	capability, err := contract.Capability()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contract.Export: capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			console := newConsole(setup.Lifetime.Context(), directory, os.Getenv("FLAME_WORKSPACE_CONSOLE_CHROME"))
			if err := setup.Cleanup("workspace console", console.close); err != nil {
				return backend.Prepared{}, err
			}
			terminal, err := console.readTool(contract.Terminal, pluginsdk.ToolConfig{Name: "workspace_console_read_terminal", Title: "Read shared terminal output", Description: readTerminalDescription})
			if err != nil {
				return backend.Prepared{}, err
			}
			browser, err := console.readTool(contract.Browser, pluginsdk.ToolConfig{Name: "workspace_console_read_browser_page", Title: "Read a shared browser tab", Description: readBrowserPageDescription})
			if err != nil {
				return backend.Prepared{}, err
			}
			channel, err := method.ImplementQuery(func(ctx context.Context, request contract.ChannelRequest) (contract.ChannelAddress, error) {
				invocation, found := framecall.InvocationFrom(ctx)
				if !found || invocation.Origin != extension.Human {
					return contract.ChannelAddress{}, refused("a human must open the workspace surface")
				}
				return console.prepare(ctx, setup.Runtime, request)
			})
			if err != nil {
				return backend.Prepared{}, err
			}

			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contract.Export: {channel}},
				ToolSummary:   toolSummary,
				Tools:         []pluginsdk.Tool{terminal, browser},
			}, nil
		},
	}, nil
}

type shareInput struct {
	Reference string `json:"reference" jsonschema:"required" jsonschema_description:"Share reference from the user's message."`
}

func (c *console) readTool(surface contract.Surface, config pluginsdk.ToolConfig) (pluginsdk.Tool, error) {
	return pluginsdk.NewQueryTool(config, func(ctx context.Context, input shareInput) (observation, error) {
		return c.inspect(ctx, surface, input.Reference)
	})
}

func main() { backend.Main(newUnit) }
