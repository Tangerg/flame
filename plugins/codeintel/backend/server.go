package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/codeintel/internal/analyzer"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codeintel"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const serverInstructions = "Look up definitions, references, symbols and diagnostics in workspace code through language servers."

func newServer(analysis *analyzer.Analyzer, formatting formatter) (*sdk.Server, error) {
	if analysis == nil {
		return nil, errors.New("code intelligence: analyzer is required")
	}
	contract, err := codeintel.Contract()
	if err != nil {
		return nil, err
	}
	format, err := codeintel.FormatMethod()
	if err != nil {
		return nil, err
	}
	inspect, err := codeintel.InspectMethod()
	if err != nil {
		return nil, err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.codeintel", Version: "1.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}
	lsp, err := newQuery(analysis)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(
		pluginsdk.RegisterTools(server, lsp),
		format.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[codeintel.Document]) (codeintel.Transformation, error) {
			return formatting.formatDocument(ctx, command.Input)
		}),
		inspect.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[codeintel.Inspection]) (codeintel.Report, error) {
			return analysis.Inspect(ctx, command.Input)
		}),
		backend.BindCapability("code-intelligence", contract),
	); err != nil {
		return nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, err
	}
	return server, nil
}
