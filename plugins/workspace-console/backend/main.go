package main

import (
	"context"
	"errors"
	"os"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/tool"
)

const toolSummary = "Read a live terminal or browser page the user shared from the Dock."

const (
	readTerminalDescription = "Read recent output from the Dock terminal the user shared.\n\n" +
		"Use the reference in the user's message. If sharing ended, ask the user to share the terminal again. The output can contain terminal control sequences. Use shell to run your own commands."

	readBrowserPageDescription = "View the URL, title and document text of the browser page the user shared in the Dock.\n\n" +
		"Use the reference in the user's message to inspect the shared tab, including pages that require sign-in. If sharing ended, ask the user to share it again. Only the first 12,000 characters of rendered body text are returned, including text outside the viewport."
)

func run(ctx context.Context, directory string) (err error) {
	console := newConsole(ctx, directory, os.Getenv("FLAME_WORKSPACE_CONSOLE_CHROME"))
	defer func() { err = errors.Join(err, console.close()) }()

	method, err := contract.ChannelMethod()
	if err != nil {
		return err
	}
	capability, err := contract.Capability()
	if err != nil {
		return err
	}
	terminal, err := console.readTool("terminal", pluginsdk.ToolConfig{Name: "read_terminal", Title: "Read shared terminal output", Description: readTerminalDescription})
	if err != nil {
		return err
	}
	browser, err := console.readTool("browser", pluginsdk.ToolConfig{Name: "read_browser_page", Title: "Read a shared browser tab", Description: readBrowserPageDescription})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name:          "workspace_console",
		Contributions: map[string]*plugincontract.Capability{contract.Export: capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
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
				Tools:         []tool.Tool{terminal, browser},
			}, nil
		},
	})
}

type shareInput struct {
	Reference string `json:"reference" jsonschema:"required" jsonschema_description:"Share reference from the user's message."`
}

func (c *console) readTool(surface string, config pluginsdk.ToolConfig) (tool.Tool, error) {
	config.Effect = tool.EffectSafe
	return pluginsdk.NewTool(config, func(ctx context.Context, input shareInput) (observation, error) {
		result, err := c.inspect(ctx, surface, input.Reference)
		return result, pluginsdk.RefusedToolFailure(err)
	})
}

func main() { backend.Main("workspace_console", run) }
