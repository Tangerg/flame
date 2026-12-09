package main

import (
	"context"
	"errors"
	"os"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/tool"
)

const serverInstructions = "Read the Dock terminal and browser views the user shares with you."

const (
	readTerminalDescription = "Read recent output from the Dock terminal the user shared.\n\n" +
		"Pass the share reference from the user's message; the user creates it with Share with AI. If it stops working, ask the user to share again. Output may contain terminal control sequences. This tool only reads; run commands with shell."

	readBrowserPageDescription = "Read the URL, title and visible text of the Dock browser page the user shared.\n\n" +
		"Pass the share reference from the user's message; the user creates it with Share with AI. If it stops working, ask the user to share again. Text after the first 12,000 characters is cut off."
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
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.workspace-console", Version: "1.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	operations, err := pluginmcp.NewBackend(server)
	if err != nil {
		return err
	}
	if err := method.RegisterServer(operations, nil, func(ctx context.Context, _ *sdk.ServerSession, call pluginmcp.Command[contract.ChannelRequest]) (contract.ChannelAddress, error) {
		invocation, err := pluginmcp.InvocationFromContext(ctx)
		if err != nil {
			return contract.ChannelAddress{}, err
		}
		if invocation.Origin != extension.Human {
			return contract.ChannelAddress{}, refused("a human must open the workspace surface")
		}
		return console.prepare(call.Input)
	}); err != nil {
		return err
	}
	if err := operations.BindCapability(contract.Export, capability); err != nil {
		return err
	}

	terminal, err := console.readTool("read_terminal", "terminal", readTerminalDescription)
	if err != nil {
		return err
	}
	browser, err := console.readTool("read_browser_page", "browser", readBrowserPageDescription)
	if err != nil {
		return err
	}
	if err := pluginsdk.RegisterTools(server, terminal, browser); err != nil {
		return err
	}
	if err := operations.Publish(); err != nil {
		return err
	}
	return server.Run(ctx, &sdk.StdioTransport{})
}

type shareInput struct {
	Reference string `json:"reference" jsonschema:"required" jsonschema_description:"Share reference from the user's message."`
}

func (c *console) readTool(name, surface, description string) (tool.Tool, error) {
	return pluginsdk.NewTool(tool.FuncConfig{Name: name, Description: description, Effect: tool.EffectSafe}, func(ctx context.Context, input shareInput) (observation, error) {
		result, err := c.inspect(ctx, surface, input.Reference)
		return result, pluginsdk.RefusedToolFailure(err)
	})
}

func main() { backend.Main("workspace_console", run) }
