package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/backend"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	published "github.com/Tangerg/flame/plugins/analysis/contracts"
	"github.com/Tangerg/flame/plugins/analysis/contracts/quotes"
	"github.com/Tangerg/flame/plugins/analysis/internal/wire"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/tool"
)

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

func humanCommand[I, O any](prepare func(context.Context, I) (pluginstorage.CommandPlan[O], error)) func(context.Context, *sdk.ServerSession, I) (pluginstorage.CommandPlan[O], error) {
	return func(ctx context.Context, _ *sdk.ServerSession, input I) (pluginstorage.CommandPlan[O], error) {
		invocation, err := pluginmcp.InvocationFromContext(ctx)
		if err != nil {
			return pluginstorage.CommandPlan[O]{}, err
		}
		if invocation.Origin != extension.Human {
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
	methods := pluginmcp.NewMethodSet(capability)
	ingest := pluginmcp.Implement[wire.ImportInput, wire.Dataset](methods, wire.ImportSales)
	datasets := pluginmcp.Implement[wire.ProjectInput, []wire.Dataset](methods, wire.ListSales)
	source := pluginmcp.Implement[wire.ExactDataset, wire.Source](methods, wire.ReadSales)
	calculate := pluginmcp.Implement[wire.RunInput, wire.Result](methods, wire.RunSales)
	results := pluginmcp.Implement[wire.DatasetRef, []wire.ResultRef](methods, wire.ListResults)
	read := pluginmcp.Implement[wire.ResultInput, wire.ResultView](methods, wire.ReadResult)
	if err := methods.Err(); err != nil {
		return err
	}
	quoteCapability, normalize, err := quotes.Contract()
	if err != nil {
		return err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.analysis", Version: "1.0.0"}, nil)
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return err
	}
	if err := errors.Join(
		pluginstorage.RegisterReceipts(backend, store.db),
		pluginstorage.RegisterCommand(backend, store.db, ingest, classify, humanCommand(store.ingest)),
		pluginstorage.RegisterCommand(backend, store.db, calculate, classify, humanCommand(store.calculate)),
		datasets.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ProjectInput]) ([]wire.Dataset, error) {
			return store.datasets(ctx, command.Input.Project)
		}),
		source.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ExactDataset]) (wire.Source, error) {
			return store.source(ctx, command.Input)
		}),
		results.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.DatasetRef]) ([]wire.ResultRef, error) {
			return store.results(ctx, command.Input)
		}),
		read.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ResultInput]) (wire.ResultView, error) {
			return store.result(ctx, command.Input)
		}),
		normalize.RegisterServer(backend, nil, func(_ context.Context, _ *sdk.ServerSession, command pluginmcp.Command[quotes.Input]) (quotes.Result, error) {
			return normalizeQuotes(command.Input), nil
		}),
		backend.BindCapability("sales-analysis", capability),
		backend.BindCapability(quotes.Export, quoteCapability),
	); err != nil {
		return err
	}
	readResult, err := tool.NewFunc(tool.FuncConfig{Name: "read_sales_result", Description: read.Descriptor().Description, Effect: tool.EffectSafe}, func(ctx context.Context, input struct {
		ResultID string `json:"resultId" jsonschema:"minLength=1,maxLength=128"`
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
	if err := pluginsdk.RegisterTools(server, readResult); err != nil {
		return err
	}
	if err := backend.Publish(); err != nil {
		return err
	}
	return server.Run(ctx, &sdk.StdioTransport{})
}

func main() { backend.Main("sales analysis", serve) }
