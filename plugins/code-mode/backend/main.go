package main

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/backend"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/codemode"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func run(ctx context.Context, _ string) (err error) {
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.code-mode", Version: "1.0.0"}, nil)
	plugin, err := pluginmcp.NewBackend(server)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, plugin.Close()) }()
	method, err := codemode.RunMethod()
	if err != nil {
		return err
	}
	if err := method.RegisterServer(plugin, nil, runScript); err != nil {
		return err
	}
	contract, err := codemode.Contract()
	if err != nil {
		return err
	}
	if err := plugin.BindCapability("code-mode", contract); err != nil {
		return err
	}
	if err := plugin.Publish(); err != nil {
		return err
	}
	return server.Run(ctx, &sdk.StdioTransport{})
}

type scriptHost struct {
	names        []string
	descriptions map[string]string
	grant        pluginmcp.CallbackRef
	method       *pluginmcp.Method[codemode.ToolRequest, codemode.Settlement]
}

func (h *scriptHost) call(ctx context.Context, input codemode.ToolRequest) (codemode.Settlement, error) {
	return pluginmcp.CallHost(ctx, h.grant, h.method, "", input)
}

func runScript(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[codemode.Request]) (codemode.Outcome, error) {
	grant, err := pluginmcp.CallbackFromContext(ctx)
	if err != nil {
		return codemode.Outcome{}, err
	}
	method, err := codemode.ToolMethod()
	if err != nil {
		return codemode.Outcome{}, err
	}
	host := &scriptHost{grant: grant, method: method, descriptions: make(map[string]string, len(command.Input.Tools))}
	for _, tool := range command.Input.Tools {
		encoded, err := json.Marshal(tool)
		if err != nil {
			return codemode.Outcome{}, err
		}
		host.names = append(host.names, tool.Name)
		host.descriptions[tool.Name] = string(encoded)
	}
	ctx, cancel := context.WithCancel(ctx)
	machine, err := start(ctx, host)
	if err != nil {
		cancel()
		return codemode.Outcome{}, err
	}
	defer func() {
		cancel()
		machine.close()
	}()
	return machine.run(command.Input.Script)
}

func main() { backend.Main("code-mode", run) }
