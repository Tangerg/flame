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
			runNowCommand, err := contracts.RunNow.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input wire.ItemInput) (schedule.RunReference, error) {
				reference, err := runNow(ctx, db, store, setup.Runtime, invocation, input)
				return reference, pluginsdk.Refuse(err, classify)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: append(management, list, runNowCommand)},
				ToolSummary:   toolSummary,
				Tools:         modelTools,
				Receipts:      pluginstorage.Receipts(db),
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

func (t toolCommands) list(ctx context.Context, in wire.ListInput) (wire.Page, error) {
	page, err := listSchedules(ctx, t.store, in)
	if err != nil {
		return wire.Page{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", listSchedulesTool, err))
	}
	return page, nil
}

func (t toolCommands) create(ctx context.Context, input createScheduleArgs) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
	draft, err := input.draft(timezone.Host)
	if err != nil {
		return pluginstorage.CommandPlan[schedule.Snapshot]{}, err
	}
	return definitionPlan(t.coordinator.PrepareCreate(ctx, draft))
}

func (t toolCommands) update(ctx context.Context, input scheduling.UpdateCommand) (pluginstorage.CommandPlan[schedule.Snapshot], error) {
	return definitionPlan(t.coordinator.PrepareUpdate(ctx, input))
}

func (t toolCommands) run(ctx context.Context, command frame.Invocation, input wire.ItemInput) (schedule.RunReference, error) {
	return captureManual(ctx, t.db, t.store, t.runtime, command, input)
}

func (t toolCommands) delete(ctx context.Context, input wire.DeleteInput) (pluginstorage.CommandPlan[wire.DeleteResult], error) {
	return prepareScheduleDeletion(ctx, t.coordinator, input)
}

func newRunIdentity() (identity.SessionID, identity.RunID, error) {
	sessionID, err := identity.NewSession(uuid.NewString())
	if err != nil {
		return identity.SessionID{}, identity.RunID{}, err
	}
	runID, err := identity.NewRun(uuid.NewString())
	return sessionID, runID, err
}
