package main

import (
	"context"
	"errors"
	"sync"

	rpc "github.com/Tangerg/flame/plugins/filewatch/internal/contract"
	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	"github.com/Tangerg/flame/plugins/filewatch/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

const contribution = "filewatch-operations"

func newUnit(store *store) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	active := &activeWatcher{store: store}
	configure, configureErr := pluginstorage.CommandImplementation(store.db, contracts.Configure, classify, func(ctx context.Context, input wire.ConfigureInput) (pluginstorage.CommandPlan[filewatch.Snapshot], error) {
		if input.Trigger != nil && input.Trigger.TargetSessionID != "" {
			invocation, found := framecall.InvocationFrom(ctx)
			if !found || invocation.Origin != extension.Human {
				return pluginstorage.CommandPlan[filewatch.Snapshot]{}, filewatch.ErrInvalid
			}
		}
		return store.prepareConfiguration(ctx, input.ExpectedRevision, input.Trigger)
	})
	get, getErr := contracts.Get.ImplementQuery(func(ctx context.Context, _ struct{}) (filewatch.Snapshot, error) {
		configuration, err := store.configuration(ctx)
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
		return active.status(), nil
	})
	if err := errors.Join(configureErr, getErr, eventsErr, eventErr, statusErr); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "filewatch",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {configure, get, events, event, status}},
				Receipts:      pluginstorage.Receipts(store.db),
				Activate: func(ctx context.Context) error {
					return active.start(ctx, setup, setup.Source(contribution, contracts.Capability))
				},
			}, nil
		},
	}, nil
}

type activeWatcher struct {
	store   *store
	mu      sync.Mutex
	watcher *watcher
}

func (a *activeWatcher) status() filewatch.Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.watcher == nil {
		return filewatch.Status{Phase: filewatch.Inactive}
	}
	return a.watcher.snapshot()
}

func (a *activeWatcher) start(ctx context.Context, setup backend.Setup, source protocol.Source) error {
	if setup.Runtime == nil {
		return errors.New("filewatch: the Runtime connection is required")
	}
	host := &runHost{client: setup.Runtime, source: source}
	call, err := setup.Background(ctx)
	if err != nil {
		return err
	}
	discovery, err := host.client.Discover(call)
	if err != nil {
		return err
	}
	if err := pluginstorage.CheckRuntimeTarget(ctx, a.store.db, discovery.Store); err != nil {
		return err
	}
	watcher, err := newWatcher(a.store, host, discovery.Scope, setup, contribution)
	if err != nil {
		return err
	}
	if err := pluginstorage.BindRuntimeTarget(ctx, a.store.db, discovery.Store); err != nil {
		return err
	}
	a.mu.Lock()
	a.watcher = watcher
	a.mu.Unlock()
	return setup.Lifetime.Go(setup.Lifetime.Context(), watcher.run)
}
