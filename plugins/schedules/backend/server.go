package main

import (
	"context"
	"fmt"

	rpc "github.com/Tangerg/flame/plugins/schedules/internal/contract"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/timezone"

	frame "github.com/Tangerg/frame/sdk/go"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	"github.com/google/uuid"
)

type store interface {
	scheduling.ManagementStore
	ListPage(ctx context.Context, projectID, cursor string, limit pagination.RequestedLimit) (pagination.Page[schedule.Schedule], error)
	scheduling.WorkerStore
	scheduling.ManualQueue
	scheduling.DispatchStore
	RefuseOccurrence(context.Context, schedule.Occurrence, string) error
	QueueManual(context.Context, schedule.ManualRun) error
	CapturedManual(context.Context, identity.RunID) (schedule.ManualRun, error)
}

const contribution = "schedules-provider"

func newUnit(db framesqlite.Database, store store, paths scheduling.CWDResolver) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	coordinator, err := scheduling.New(scheduling.Dependencies{Store: store, Paths: paths, NewScheduleID: func() string { return schedule.IDPrefix + uuid.NewString() }})
	if err != nil {
		return backend.Unit{}, err
	}
	scanner, err := scheduling.NewScanner(store, store, newRunIdentity)
	if err != nil {
		return backend.Unit{}, err
	}
	list, err := contracts.List.ImplementQuery(func(ctx context.Context, input wire.ListInput) (wire.Page, error) {
		page, err := listSchedules(ctx, store, input)
		return page, pluginsdk.Refuse(err, classify)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	management, err := managementCommands(db, contracts, coordinator)
	if err != nil {
		return backend.Unit{}, err
	}
	handlers := scheduleServer{db: db, store: store, scanner: scanner}
	return backend.Unit{
		Name:          "schedules",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			modelTools, err := buildSchedules(toolCommands{coordinator: coordinator, db: db, store: store, runtime: setup.Runtime})
			if err != nil {
				return backend.Prepared{}, err
			}
			runNowCommand, err := contracts.RunNow.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ wire.ItemInput) (schedule.RunReference, error) {
				reference, err := runNow(ctx, db, store, setup.Runtime, admittedCommand{id: invocation.CommandID(), admitted: invocation.Input()})
				return reference, pluginsdk.Refuse(err, classify)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: append(management, list, runNowCommand)},
				ToolSummary:   toolSummary,
				Tools:         modelTools,
				ToolReceipts: func(ctx context.Context, request pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
					return toolReceipt(ctx, db, request)
				},
				Receipts: pluginstorage.Receipts(db),
				Activate: func(ctx context.Context) error {
					return handlers.activate(ctx, setup)
				},
			}, nil
		},
	}, nil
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
	rows := make([]schedule.Snapshot, len(page.Rows))
	for i, value := range page.Rows {
		rows[i] = value.Snapshot()
	}
	return wire.Page{Rows: rows, NextCursor: page.NextCursor}, nil
}

func (s scheduleServer) activate(ctx context.Context, setup backend.Setup) error {
	if setup.Runtime == nil {
		return nil
	}
	call, err := setup.Background(ctx)
	if err != nil {
		return err
	}
	host, err := connectRunHost(call, s.db, setup.Runtime)
	if err != nil {
		return err
	}
	scanner, err := newScheduleScanner(s.db, s.store, s.scanner, host, setup)
	if err != nil {
		return err
	}
	return setup.Lifetime.Go(setup.Lifetime.Context(), scanner.run)
}

type toolCommands struct {
	coordinator *scheduling.Coordinator
	db          framesqlite.Database
	store       store
	runtime     *runtimeclient.Client
}

func admittedToolCommand(ctx context.Context) (admittedCommand, error) {
	id, err := pluginsdk.ToolCommandID(ctx)
	if err != nil {
		return admittedCommand{}, err
	}
	input, err := pluginsdk.ToolInput(ctx)
	return admittedCommand{id: id, admitted: input}, err
}

func (t toolCommands) list(ctx context.Context, in wire.ListInput) (wire.Page, error) {
	page, err := listSchedules(ctx, t.store, in)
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

func (t toolCommands) update(ctx context.Context, _ scheduling.UpdateCommand) (schedule.Snapshot, error) {
	command, err := admittedToolCommand(ctx)
	if err != nil {
		return schedule.Snapshot{}, commandFailure(updateScheduleTool, err)
	}
	value, err := pluginstorage.Command(ctx, t.db, wire.Update, command.id, command.admitted, classify, func(ctx context.Context, input scheduling.UpdateCommand) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
		return definitionPlan(t.coordinator.PrepareUpdate(ctx, input))
	})
	return value, commandFailure(updateScheduleTool, err)
}

func (t toolCommands) run(ctx context.Context, _ wire.ItemInput) (schedule.RunReference, error) {
	command, err := admittedToolCommand(ctx)
	if err != nil {
		return schedule.RunReference{}, commandFailure(runScheduleTool, err)
	}
	value, err := captureManual(ctx, t.db, t.store, t.runtime, command)
	return value, commandFailure(runScheduleTool, err)
}

func (t toolCommands) delete(ctx context.Context, _ wire.DeleteInput) (wire.DeleteResult, error) {
	command, err := admittedToolCommand(ctx)
	if err != nil {
		return wire.DeleteResult{}, commandFailure(deleteScheduleTool, err)
	}
	value, err := pluginstorage.Command(ctx, t.db, wire.Delete, command.id, command.admitted, classify, func(ctx context.Context, input wire.DeleteInput) (pluginstorage.CommandPlan[wire.DeleteResult], error) {
		return prepareScheduleDeletion(ctx, t.coordinator, input)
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
