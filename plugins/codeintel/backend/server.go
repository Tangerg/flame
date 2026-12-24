package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/codeintel/internal/analyzer"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/codeintel"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const toolSummary = "Navigate workspace code with language servers: definitions, references, symbols and diagnostics."

func newUnit(analysis *analyzer.Analyzer, formatting formatter) (backend.Unit, error) {
	if analysis == nil {
		return backend.Unit{}, errors.New("code intelligence: analyzer is required")
	}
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
	inspection, err := inspect.ImplementQuery(analysis.Inspect)
	if err != nil {
		return backend.Unit{}, err
	}
	lsp, err := newQuery(analysis)
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "codeintel",
		Contributions: map[string]*plugincontract.Capability{"code-intelligence": contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{"code-intelligence": {formatDocument, inspection}},
				ToolSummary:   toolSummary,
				Tools:         []pluginsdk.Tool{lsp},
			}, nil
		},
	}, nil
}
