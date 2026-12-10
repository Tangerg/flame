package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
)

type store interface {
	coordination.Store
	coordination.CurationStore
	coordination.ReadStore
	Reconcile(context.Context, agentmemory.Publication) (bool, error)
}

const contribution = "memory-provider"

func newUnit(db framesqlite.Database, store store, roots coordination.RootResolver) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	review, err := coordination.New(coordination.Config{Store: store, Roots: roots})
	if err != nil {
		return backend.Unit{}, err
	}
	tools, err := buildMemoryTools(review, db)
	if err != nil {
		return backend.Unit{}, err
	}
	management, err := managementCommands(db, contracts, review)
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "memory",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			handlers := memoryServer{db: db, store: store, review: review, host: setup.Host}
			searchTool, err := newAgentMemorySearch(toolSearch{store: store, roots: roots, host: setup.Host})
			if err != nil {
				return backend.Prepared{}, err
			}
			list, listErr := contracts.List.ImplementQuery(handlers.list)
			recall, recallErr := contracts.Context.ImplementQuery(handlers.context)
			maintain, maintainErr := contracts.Maintain.ImplementInvocation(handlers.maintain)
			if err := errors.Join(listErr, recallErr, maintainErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: append(management, list, recall, maintain)},
				ToolSummary:   toolSummary,
				Tools:         append(tools, searchTool),
				ToolReceipts: func(ctx context.Context, request pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
					return memoryToolReceipt(ctx, db, request)
				},
				Receipts: pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}

type memoryServer struct {
	db     framesqlite.Database
	store  store
	review *coordination.Coordinator
	host   frame.Service
}

func (m memoryServer) list(ctx context.Context, input rpc.ListInput) (rpc.Page, error) {
	limit, err := pagination.ParseLimit(input.Limit)
	if err != nil {
		return rpc.Page{}, pluginsdk.Refuse(err, classify)
	}
	page, err := m.review.List(ctx, coordination.ListInput{Scope: input.Scope, Location: coordination.Location{CWD: input.CWD, Project: input.Project}, Cursor: input.Cursor, Limit: limit})
	return rpc.Page{Rows: rpc.NewItems(page.Rows), NextCursor: page.NextCursor, Capacity: agentmemory.MaxVisiblePerTarget}, pluginsdk.Refuse(err, classify)
}

type toolSearch struct {
	store store
	roots coordination.RootResolver
	host  frame.Service
}

func (s toolSearch) Search(ctx context.Context, query string, topK int) ([]agentmemory.Item, error) {
	scope, err := pluginsdk.ToolContextFromContext(ctx)
	if err != nil {
		return nil, err
	}
	project, err := coordination.ProjectTarget(s.roots, coordination.Location{CWD: scope.CWD, Project: scope.Project})
	if err != nil {
		return nil, err
	}
	var embed func(context.Context) (coordination.Embedder, error)
	if scope.EmbeddingSpace != "" {
		embed = func(context.Context) (coordination.Embedder, error) {
			if s.host == nil {
				return nil, errors.New("memory: the Runtime host is required")
			}
			return remoteModels{host: s.host, space: scope.EmbeddingSpace}, nil
		}
	}
	read, err := coordination.NewReadModel(s.store, embed)
	if err != nil {
		return nil, err
	}
	return read.Search(ctx, project, query, topK)
}
