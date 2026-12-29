package main

import (
	"context"
	"errors"
	"path/filepath"

	rpc "github.com/Tangerg/flame/plugins/schedules/internal/contract"
	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

const contribution = "schedules-provider"

func newUnit(data string) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "schedules.db"), sqlite.Schema()...)
			if err != nil {
				return backend.Prepared{}, err
			}
			store := sqlite.NewScheduleStore(db)
			schedules := definitions{db: db, store: store, runtime: setup.Runtime}
			firings := &runs{db: db, store: store, setup: setup, source: setup.Source(contribution, contracts.Capability)}

			list, listErr := contracts.List.ImplementQuery(schedules.list)
			create, createErr := contracts.Create.ImplementInvocation(schedules.create)
			update, updateErr := contracts.Update.ImplementInvocation(schedules.update)
			remove, removeErr := pluginstorage.CommandImplementation(db, contracts.Delete, classify, schedules.remove)
			run, runErr := contracts.RunNow.ImplementInvocation(firings.request)
			tools, toolsErr := modelTools(schedules, firings)
			if err := errors.Join(listErr, createErr, updateErr, removeErr, runErr, toolsErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {list, create, update, remove, run}},
				ToolSummary:   toolSummary,
				Tools:         tools,
				Receipts:      receipts{ReceiptStore: pluginstorage.Receipts(db), firings: store},
				Activate: func(ctx context.Context) error {
					if setup.Runtime == nil {
						return nil
					}
					calling, err := setup.Background(ctx)
					if err != nil {
						return err
					}
					if err := firings.connect(calling); err != nil {
						return err
					}
					return setup.Lifetime.Go(setup.Lifetime.Context(), firings.work)
				},
			}, nil
		},
	}, nil
}
