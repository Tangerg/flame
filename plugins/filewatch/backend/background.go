package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	"github.com/Tangerg/flame/plugins/filewatch/internal/wire"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// watcher owns the background work of the installation. observe retains what
// Runtime sees and dispatch starts a Run for it. They meet only in the store, so
// a start that takes long does not hold up the watch.
type watcher struct {
	store  *store
	setup  backend.Setup
	source protocol.Source
	scope  string

	configured signal
	captured   signal
	progressed signal

	mu     sync.Mutex
	status filewatch.Status
}

func newWatcher(store *store, setup backend.Setup, source protocol.Source) *watcher {
	return &watcher{
		store: store, setup: setup, source: source,
		configured: newSignal(), captured: newSignal(), progressed: newSignal(),
		status: filewatch.Status{Phase: filewatch.Inactive},
	}
}

// signal wakes a loop that then reads what changed from its owner.
type signal chan struct{}

func newSignal() signal { return make(signal, 1) }

func (s signal) raise() {
	select {
	case s <- struct{}{}:
	default:
	}
}

func (w *watcher) start(ctx context.Context) error {
	if w.setup.Runtime == nil {
		return errors.New("filewatch: the Runtime connection is required")
	}
	calling, err := w.setup.Background(ctx)
	if err != nil {
		return err
	}
	discovery, err := w.setup.Runtime.Discover(calling)
	if err != nil {
		return err
	}
	if err := pluginstorage.BindRuntimeTarget(ctx, w.store.db, discovery.Store); err != nil {
		return err
	}
	w.scope = discovery.Scope
	lifetime := w.setup.Lifetime
	for _, work := range []func(context.Context){w.observe, w.dispatch, w.followRuns} {
		if err := lifetime.Go(lifetime.Context(), work); err != nil {
			return err
		}
	}
	return nil
}

func (w *watcher) configure(ctx context.Context, command frame.Invocation, input wire.ConfigureInput) (filewatch.Snapshot, error) {
	configured, err := pluginstorage.Invoke(ctx, w.store.db, command, classify, func(ctx context.Context) (pluginstorage.CommandPlan[filewatch.Snapshot], error) {
		if input.Trigger != nil && input.Trigger.TargetSessionID != "" {
			invocation, found := framecall.InvocationFrom(ctx)
			if !found || invocation.Origin != extension.Human {
				return pluginstorage.CommandPlan[filewatch.Snapshot]{}, filewatch.ErrInvalid
			}
		}
		return configurations.Update(ctx, w.store.db, func(configuration filewatch.Configuration) (filewatch.Configuration, error) {
			return configuration.Replace(input.ExpectedRevision, input.Trigger)
		}, filewatch.Configuration.Snapshot)
	})
	if err == nil {
		w.configured.raise()
	}
	return configured, err
}

func (w *watcher) snapshot() filewatch.Status {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}

func (w *watcher) report(ctx context.Context, change func(*filewatch.Status)) {
	w.mu.Lock()
	previous := w.status
	change(&w.status)
	changed := w.status != previous
	w.mu.Unlock()
	if changed {
		w.announce(ctx)
	}
}

func (w *watcher) announce(ctx context.Context) {
	if err := w.setup.Announce(ctx, w.source); err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "filewatch: announce a change", "error", err)
	}
}
