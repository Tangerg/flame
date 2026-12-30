package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/plugins/memory/internal/sqlite"
	"github.com/Tangerg/flame/plugins/memory/internal/wire"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	databaseFile            = "memory.db"
	operationsContribution  = "memory-operations"
	contextContribution     = "memory-context"
	maintenanceContribution = "memory-maintenance"
)

func newUnit(data string) (backend.Unit, error) {
	contracts, contractsErr := rpc.NewContracts()
	runContext, runContextErr := pluginsdk.RunContextContract()
	afterRun, afterRunErr := runmaintenance.Contract()
	contribute, contributeErr := pluginsdk.RunContextMethod()
	complete, completeErr := runmaintenance.CompleteMethod()
	if err := errors.Join(contractsErr, runContextErr, afterRunErr, contributeErr, completeErr); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{
			operationsContribution: contracts.Capability, contextContribution: runContext, maintenanceContribution: afterRun,
		},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, databaseFile), sqlite.Schema()...)
			if err != nil {
				return backend.Prepared{}, err
			}
			store := sqlite.NewAgentMemoryStore(db)
			coordinator, err := coordination.New(coordination.Config{Store: store})
			if err != nil {
				return backend.Prepared{}, err
			}
			management, err := managementCommands(db, contracts, coordinator)
			if err != nil {
				return backend.Prepared{}, err
			}
			read, err := coordination.NewReadModel(store, embedder(setup.Host))
			if err != nil {
				return backend.Prepared{}, err
			}
			tools, err := buildMemoryTools(memoryTools{coordinator: coordinator, read: read}, db)
			if err != nil {
				return backend.Prepared{}, err
			}
			learning := learner{db: db, store: store, setup: setup, operations: setup.Source(operationsContribution, contracts.Capability)}
			list, listErr := contracts.List.ImplementQuery(listItems(coordinator))
			recall, recallErr := contribute.ImplementQuery(recaller{read: read}.contribute)
			learn, learnErr := complete.ImplementInvocation(learning.complete)
			if err := errors.Join(listErr, recallErr, learnErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{
					operationsContribution:  append(management, list),
					contextContribution:     {recall},
					maintenanceContribution: {learn},
				},
				ToolSummary: toolSummary,
				Tools:       tools,
				Receipts:    pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}

func listItems(coordinator *coordination.Coordinator) func(context.Context, wire.ListInput) (wire.Page, error) {
	return func(ctx context.Context, input wire.ListInput) (wire.Page, error) {
		limit, err := pagination.ParseLimit(input.Limit)
		if err != nil {
			return wire.Page{}, pluginsdk.Refuse(err, classify)
		}
		page, err := coordinator.List(ctx, coordination.ListInput{Scope: input.Scope, Location: coordination.Location{CWD: input.CWD, Project: input.Project}, Cursor: input.Cursor, Limit: limit})
		return wire.Page{Rows: wire.NewItems(page.Rows), NextCursor: page.NextCursor, Capacity: agentmemory.MaxVisiblePerTarget}, pluginsdk.Refuse(err, classify)
	}
}

// embedder places texts in the space of the user's embedding model.
func embedder(host frame.Service) coordination.Embed {
	return func(ctx context.Context, texts []string) (coordination.Embeddings, error) {
		embedded, err := pluginsdk.EmbedTexts(ctx, host, texts)
		if refusal, refused := frame.RefusalOf(err); refused && refusal.Code == pluginsdk.ModelRoleUnconfigured {
			err = coordination.ErrNoEmbeddings
		}
		return coordination.Embeddings(embedded), err
	}
}
