package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/pagination"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

type store interface {
	coordination.Store
	coordination.CurationStore
	coordination.ReadStore
	Reconcile(context.Context, agentmemory.Publication) (bool, error)
}

func registerServer(server *sdk.Server, db framesqlite.Database, store store, roots coordination.RootResolver) error {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return err
	}
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return err
	}
	review, err := coordination.New(coordination.Config{Store: store, Roots: roots})
	if err != nil {
		return err
	}
	searchTool, err := newAgentMemorySearch(toolSearch{store: store, roots: roots})
	if err != nil {
		return err
	}
	tools, err := buildMemoryTools(review, db)
	if err != nil {
		return err
	}
	if err := pluginsdk.RegisterTools(server, append(tools, searchTool)...); err != nil {
		return err
	}
	toolReceipts, err := pluginsdk.ToolReceiptQuery()
	if err != nil {
		return err
	}
	handlers := memoryServer{db: db, store: store, review: review}
	if err := errors.Join(
		pluginstorage.RegisterReceipts(backend, db),
		toolReceipts.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginmcp.ReceiptRequest]) (pluginsdk.ToolReceipt, error) {
			return memoryToolReceipt(ctx, db, command.Input)
		}),
		contracts.List.RegisterServer(backend, classify, handlers.list),
		registerManagementCommands(backend, db, contracts, review),
		contracts.Context.RegisterServer(backend, classify, handlers.context),
		contracts.Maintain.RegisterServer(backend, classify, handlers.maintain),
	); err != nil {
		return err
	}
	if err := backend.BindCapability("memory", contracts.Capability); err != nil {
		return err
	}
	return backend.Publish()
}

type memoryServer struct {
	db     framesqlite.Database
	store  store
	review *coordination.Coordinator
}

func (m memoryServer) list(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[rpc.ListInput]) (rpc.Page, error) {
	input := command.Input
	limit, err := pagination.ParseLimit(input.Limit)
	if err != nil {
		return rpc.Page{}, err
	}
	page, err := m.review.List(ctx, coordination.ListInput{Scope: input.Scope, Location: coordination.Location{CWD: input.CWD, Project: input.Project}, Cursor: input.Cursor, Limit: limit})
	return rpc.Page{Rows: rpc.NewItems(page.Rows), NextCursor: page.NextCursor, Capacity: agentmemory.MaxVisiblePerTarget}, err
}

type toolSearch struct {
	store store
	roots coordination.RootResolver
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
			grant, err := pluginmcp.CallbackFromContext(ctx)
			if err != nil {
				return nil, err
			}
			return remoteModels{grant: grant, space: scope.EmbeddingSpace}, nil
		}
	}
	read, err := coordination.NewReadModel(s.store, embed)
	if err != nil {
		return nil, err
	}
	return read.Search(ctx, project, query, topK)
}
