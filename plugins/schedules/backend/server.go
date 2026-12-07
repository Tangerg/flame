package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	rpc "github.com/Tangerg/flame/plugins/schedules/internal/contract"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/timezone"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/google/uuid"
)

type store interface {
	scheduling.ManagementStore
	ListPage(ctx context.Context, projectID, cursor string, limit pagination.RequestedLimit) (pagination.Page[scheduling.CatalogEntry], error)
	scheduling.WorkerStore
	scheduling.ManualQueue
	scheduling.DispatchStore
	RefuseOccurrence(context.Context, schedule.Occurrence, string) error
	QueueManual(context.Context, schedule.ManualRun) error
	CapturedManual(context.Context, identity.RunID) (schedule.ManualRun, error)
}

func registerServer(server *sdk.Server, db framesqlite.Database, store store, paths scheduling.CWDResolver) (*pluginmcp.Backend, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return nil, err
	}
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}

	coordinator, err := scheduling.New(scheduling.Dependencies{Store: store, Paths: paths, NewScheduleID: func() string { return schedule.IDPrefix + uuid.NewString() }})
	if err != nil {
		return nil, err
	}
	scanner, err := scheduling.NewScanner(store, store, newRunIdentity)
	if err != nil {
		return nil, err
	}
	commands := toolCommands{coordinator: coordinator, db: db, store: store}
	modelTools, err := buildSchedules(commands)
	if err != nil {
		return nil, err
	}
	if err := pluginsdk.RegisterTools(server, modelTools...); err != nil {
		return nil, err
	}
	toolReceipts, err := pluginsdk.ToolReceiptQuery()
	if err != nil {
		return nil, err
	}
	handlers := scheduleServer{db: db, store: store, scanner: scanner}
	if err := errors.Join(
		pluginstorage.RegisterReceipts(backend, db),
		toolReceipts.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginmcp.ReceiptRequest]) (pluginsdk.ToolReceipt, error) {
			return toolReceipt(ctx, db, command.Input)
		}),
		contracts.List.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ListInput]) (wire.Page, error) {
			return listSchedules(ctx, store, command.Input)
		}),
		registerManagementCommands(backend, db, contracts, coordinator),
		contracts.RunNow.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ItemInput]) (scheduling.RunReference, error) {
			return runNow(ctx, db, store, command)
		}),
	); err != nil {
		return nil, err
	}
	if err := backend.BindCapability(wire.CapabilityReference, contracts.Capability); err != nil {
		return nil, err
	}
	if err := backend.OnSetup(handlers.setup); err != nil {
		return nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, err
	}
	return backend, nil
}

type scheduleServer struct {
	db      framesqlite.Database
	store   store
	scanner *scheduling.Scanner
}

func listSchedules(ctx context.Context, store store, input wire.ListInput) (wire.Page, error) {
	limit, err := pagination.ParseLimit(input.Limit)
	if err != nil {
		return wire.Page{}, err
	}
	page, err := store.ListPage(ctx, input.ProjectID, input.Cursor, limit)
	if err != nil {
		return wire.Page{}, err
	}
	rows := make([]wire.CatalogEntry, len(page.Rows))
	for i, value := range page.Rows {
		rows[i] = wire.CatalogEntry{
			CatalogDefinition: wire.CatalogDefinition(value.Definition.Snapshot()),
			LatestRun:         value.LatestRun,
		}
	}
	return wire.Page{Rows: rows, NextCursor: page.NextCursor}, nil
}

func (s scheduleServer) setup(ctx context.Context, setup pluginmcp.Setup) (io.Closer, error) {
	values := setup.Contributions()
	for _, value := range values {
		if value.Export != wire.CapabilityReference || value.Background == nil {
			continue
		}
		host, release, err := connectRunHost(ctx, s.db)
		if err != nil {
			return nil, err
		}
		background, err := newBackground(ctx, s.db, s.store, s.scanner, host, value.ID, *value.Background, release)
		if err != nil {
			return nil, errors.Join(err, release())
		}
		return background, nil
	}
	return nil, nil
}

type toolCommands struct {
	coordinator *scheduling.Coordinator
	db          framesqlite.Database
	store       store
}

func admittedToolCommand(ctx context.Context) (admittedCommand, error) {
	id, err := pluginsdk.ToolCommandID(ctx)
	if err != nil {
		return admittedCommand{}, err
	}
	input, err := pluginmcp.RequestInput(ctx)
	return admittedCommand{id: id, admitted: input}, err
}

func (t toolCommands) list(ctx context.Context, in listScheduleArgs) (wire.Page, error) {
	page, err := listSchedules(ctx, t.store, wire.ListInput{Cursor: in.Cursor})
	if err != nil {
		return wire.Page{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", listSchedulesTool, err))
	}
	return page, nil
}

func (t toolCommands) create(ctx context.Context, _ createScheduleArgs) (schedule.Snapshot, error) {
	command, err := admittedToolCommand(ctx)
	if err != nil {
		return schedule.Snapshot{}, commandFailure(createScheduleTool, err)
	}
	value, err := pluginstorage.Command(ctx, t.db, wire.Create, command.id, command.admitted, classify, func(ctx context.Context, input createScheduleArgs) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
		draft, err := input.draft(timezone.Host)
		if err != nil {
			return pluginstorage.CommandPlan[schedule.Snapshot]{}, err
		}
		return definitionPlan(t.coordinator.PrepareCreate(ctx, draft))
	})
	return value, commandFailure(createScheduleTool, err)
}

func (t toolCommands) update(ctx context.Context, _ updateScheduleArgs) (schedule.Snapshot, error) {
	command, err := admittedToolCommand(ctx)
	if err != nil {
		return schedule.Snapshot{}, commandFailure(updateScheduleTool, err)
	}
	value, err := pluginstorage.Command(ctx, t.db, wire.Update, command.id, command.admitted, classify, func(ctx context.Context, input updateScheduleArgs) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
		return definitionPlan(t.coordinator.PrepareUpdate(ctx, input.command()))
	})
	return value, commandFailure(updateScheduleTool, err)
}

func (t toolCommands) run(ctx context.Context, _ wire.ItemInput) (scheduling.RunReference, error) {
	command, err := admittedToolCommand(ctx)
	if err != nil {
		return scheduling.RunReference{}, commandFailure(runScheduleTool, err)
	}
	value, err := captureManual(ctx, t.db, t.store, command)
	return value, commandFailure(runScheduleTool, err)
}

func (t toolCommands) delete(ctx context.Context, _ deleteScheduleArgs) (wire.DeleteResult, error) {
	command, err := admittedToolCommand(ctx)
	if err != nil {
		return wire.DeleteResult{}, commandFailure(deleteScheduleTool, err)
	}
	value, err := pluginstorage.Command(ctx, t.db, wire.Delete, command.id, command.admitted, classify, func(ctx context.Context, input deleteScheduleArgs) (pluginstorage.CommandPlan[wire.DeleteResult], error) {
		return prepareScheduleDeletion(ctx, t.coordinator, wire.DeleteInput{ID: input.ScheduleID, ExpectedRevision: input.ExpectedRevision})
	})
	return value, commandFailure(deleteScheduleTool, err)
}

func newRunIdentity() (identity.SessionID, identity.RunID, error) {
	sessionID, err := identity.NewSession(uuid.NewString())
	if err != nil {
		return identity.SessionID{}, identity.RunID{}, err
	}
	runID, err := identity.NewRun(uuid.NewString())
	return sessionID, runID, err
}
