package main

import (
	"context"
	json "encoding/json/v2"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func run(ctx context.Context, _ string) error {
	contract, err := codemode.Contract()
	if err != nil {
		return err
	}
	method, err := codemode.RunMethod()
	if err != nil {
		return err
	}
	tool, err := codemode.ToolMethod()
	if err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name:          "code-mode",
		Contributions: map[string]*plugincontract.Capability{"code-mode": contract},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			if !setup.Host.Valid() {
				return backend.Prepared{}, errors.New("code mode: the Runtime host is required")
			}
			run, err := method.ImplementQuery(func(ctx context.Context, request codemode.Request) (codemode.Outcome, error) {
				return runScript(ctx, &scriptHost{service: setup.Host, method: tool}, request)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{Contributions: map[string][]frame.Implementation{"code-mode": {run}}}, nil
		},
	})
}

type scriptHost struct {
	names        []string
	descriptions map[string]string
	service      frame.Service
	method       frame.TypedMethod[codemode.ToolRequest, codemode.Settlement]
}

// call answers inside the Runtime call that granted the script its tools: the
// process wire relays the run's invocation with the host query.
func (h *scriptHost) call(ctx context.Context, input codemode.ToolRequest) (codemode.Settlement, error) {
	return h.method.Query(ctx, h.service, input)
}

func runScript(ctx context.Context, host *scriptHost, request codemode.Request) (codemode.Outcome, error) {
	host.descriptions = make(map[string]string, len(request.Tools))
	for _, tool := range request.Tools {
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
	return machine.run(request.Script)
}

func main() { backend.Main("code-mode", run) }
