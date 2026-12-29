package main

import (
	"context"

	"github.com/Tangerg/flame/plugins/codeintel/internal/analyzer"
	"github.com/Tangerg/flame/plugins/codeintel/internal/lsp"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/codeintel"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const toolSummary = "Navigate workspace code with language servers: definitions, references, symbols and diagnostics."

func newUnit(servers []lsp.ServerSpec, formatting formatter) (backend.Unit, error) {
	contract, err := codeintel.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	format, err := codeintel.FormatMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	inspect, err := codeintel.InspectMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	formatDocument, err := format.ImplementQuery(formatting.formatDocument)
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{"code-intelligence": contract},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			analysis, err := analyzer.New(setup.Lifetime.Context(), servers)
			if err != nil {
				return backend.Prepared{}, err
			}
			if err := setup.Cleanup("language servers", analysis.Close); err != nil {
				return backend.Prepared{}, err
			}
			inspection, err := inspect.ImplementQuery(analysis.Inspect)
			if err != nil {
				return backend.Prepared{}, err
			}
			query, err := newQuery(analysis)
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{"code-intelligence": {formatDocument, inspection}},
				ToolSummary:   toolSummary,
				Tools:         []pluginsdk.Tool{query},
			}, nil
		},
	}, nil
}
