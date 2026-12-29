package main

import (
	"context"
	"errors"
	"path/filepath"

	rpc "github.com/Tangerg/flame/plugins/filewatch/internal/contract"
	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	"github.com/Tangerg/flame/plugins/filewatch/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

const contribution = "filewatch-operations"

func newUnit(data string) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			store, err := openStore(ctx, setup, filepath.Join(data, "filewatch.db"))
			if err != nil {
				return backend.Prepared{}, err
			}
			watcher := newWatcher(store, setup, setup.Source(contribution, contracts.Capability))
			configure, configureErr := contracts.Configure.ImplementInvocation(watcher.configure)
			get, getErr := contracts.Get.ImplementQuery(func(ctx context.Context, _ struct{}) (filewatch.Snapshot, error) {
				configuration, err := configurations.Read(ctx, store.db)
				return configuration.Snapshot(), pluginsdk.Refuse(err, classify)
			})
			events, eventsErr := contracts.Events.ImplementQuery(func(ctx context.Context, _ struct{}) ([]filewatch.Header, error) {
				headers, err := store.headers(ctx)
				return headers, pluginsdk.Refuse(err, classify)
			})
			event, eventErr := contracts.Event.ImplementQuery(func(ctx context.Context, input wire.EventInput) (filewatch.Event, error) {
				value, err := store.event(ctx, input.ID)
				return value, pluginsdk.Refuse(err, classify)
			})
			status, statusErr := contracts.Status.ImplementQuery(func(context.Context, struct{}) (filewatch.Status, error) {
				return watcher.snapshot(), nil
			})
			if err := errors.Join(configureErr, getErr, eventsErr, eventErr, statusErr); err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {configure, get, events, event, status}},
				Receipts:      pluginstorage.Receipts(store.db),
				Activate:      watcher.start,
			}, nil
		},
	}, nil
}
