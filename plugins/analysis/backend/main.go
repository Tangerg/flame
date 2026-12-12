package main

import (
	"context"
	"errors"
	"path/filepath"

	published "github.com/Tangerg/flame/plugins/analysis/contracts"
	"github.com/Tangerg/flame/plugins/analysis/contracts/quotes"
	"github.com/Tangerg/flame/plugins/analysis/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/tool"
)

const salesContribution = "sales-analysis"

const toolSummary = "Read the sales analysis results the user calculated in this project."

const readSalesResultDescription = "Read a calculated sales result: its monthly and total amounts and whether it is current.\n\n" +
	"The user imports data and runs calculations in the project's Sales analysis view; this tool reads finished results only. Amounts are in USD cents. current is false once the dataset or its calculation has a newer version."

func classify(err error) (string, bool) {
	switch {
	case errors.Is(err, errCSV):
		return "invalid_csv", true
	case errors.Is(err, errNoSales):
		return "no_sales_rows", true
	case errors.Is(err, errRevision):
		return "revision_conflict", true
	case errors.Is(err, errNotFound):
		return "not_found", true
	case errors.Is(err, errProject):
		return "invalid_project", true
	case errors.Is(err, errHuman):
		return "not_allowed", true
	default:
		return "", false
	}
}

func humanCommand[I, O any](prepare func(context.Context, I) (pluginstorage.CommandPlan[O], error)) func(context.Context, I) (pluginstorage.CommandPlan[O], error) {
	return func(ctx context.Context, input I) (pluginstorage.CommandPlan[O], error) {
		invocation, found := framecall.InvocationFrom(ctx)
		if !found || invocation.Origin != extension.Human {
			return pluginstorage.CommandPlan[O]{}, errHuman
		}
		return prepare(ctx, input)
	}
}

func serve(ctx context.Context, data string) (err error) {
	store, err := openStore(ctx, filepath.Join(data, "analysis.db"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.db.Close()) }()
	capability, err := plugincontract.ParseCapability([]byte(published.CapabilityJSON))
	if err != nil {
		return err
	}
	methods := plugincontract.NewMethodSet(capability)
	ingest := plugincontract.Bind[wire.ImportInput, wire.Dataset](methods, wire.ImportSales)
	datasets := plugincontract.Bind[wire.ProjectInput, []wire.Dataset](methods, wire.ListSales)
	source := plugincontract.Bind[wire.ExactDataset, wire.Source](methods, wire.ReadSales)
	calculate := plugincontract.Bind[wire.RunInput, wire.Result](methods, wire.RunSales)
	results := plugincontract.Bind[wire.DatasetRef, []wire.ResultRef](methods, wire.ListResults)
	read := plugincontract.Bind[wire.ResultInput, wire.ResultView](methods, wire.ReadResult)
	if err := methods.Err(); err != nil {
		return err
	}
	quoteCapability, normalize, err := quotes.Contract()
	if err != nil {
		return err
	}
	ingestCommand, ingestErr := pluginstorage.CommandImplementation(store.db, ingest, classify, humanCommand(store.ingest))
	calculateCommand, calculateErr := pluginstorage.CommandImplementation(store.db, calculate, classify, humanCommand(store.calculate))
	listDatasets, datasetsErr := datasets.ImplementQuery(func(ctx context.Context, input wire.ProjectInput) ([]wire.Dataset, error) {
		result, err := store.datasets(ctx, input.Project)
		return result, pluginsdk.Refuse(err, classify)
	})
	readSource, sourceErr := source.ImplementQuery(func(ctx context.Context, input wire.ExactDataset) (wire.Source, error) {
		result, err := store.source(ctx, input)
		return result, pluginsdk.Refuse(err, classify)
	})
	listResults, resultsErr := results.ImplementQuery(func(ctx context.Context, input wire.DatasetRef) ([]wire.ResultRef, error) {
		result, err := store.results(ctx, input)
		return result, pluginsdk.Refuse(err, classify)
	})
	readView, readErr := read.ImplementQuery(func(ctx context.Context, input wire.ResultInput) (wire.ResultView, error) {
		result, err := store.result(ctx, input)
		return result, pluginsdk.Refuse(err, classify)
	})
	normalizeQuery, normalizeErr := normalize.ImplementQuery(func(_ context.Context, input quotes.Input) (quotes.Result, error) {
		return normalizeQuotes(input), nil
	})
	if err := errors.Join(ingestErr, calculateErr, datasetsErr, sourceErr, resultsErr, readErr, normalizeErr); err != nil {
		return err
	}
	readResult, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: "read_sales_result", Title: "Read sales results", Description: readSalesResultDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input struct {
		ResultID string `json:"result_id" jsonschema:"minLength=1,maxLength=128" jsonschema_description:"Sales result ID from a delivery reference the user shared."`
	}) (wire.ResultView, error) {
		owner, err := pluginsdk.ToolContextFromContext(ctx)
		if err != nil {
			return wire.ResultView{}, err
		}
		result, err := store.result(ctx, wire.ResultInput{ProjectInput: wire.ProjectInput{Project: owner.Project}, ResultID: input.ResultID})
		if _, refused := classify(err); refused {
			err = tool.FailureFromCause(tool.FailureKindRejected, err)
		}
		return result, err
	})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name:          "analysis",
		Contributions: map[string]*plugincontract.Capability{salesContribution: capability, quotes.Export: quoteCapability},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{
					salesContribution: {ingestCommand, calculateCommand, listDatasets, readSource, listResults, readView},
					quotes.Export:     {normalizeQuery},
				},
				ToolSummary: toolSummary,
				Tools:       []tool.Tool{readResult},
				Receipts:    pluginstorage.Receipts(store.db),
			}, nil
		},
	})
}

func main() { backend.Main("sales analysis", serve) }
