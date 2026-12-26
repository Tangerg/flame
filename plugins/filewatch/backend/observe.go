package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"

	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/google/uuid"
)

// observe follows one revision of the rule at a time.
func (w *watcher) observe(ctx context.Context) {
	for ctx.Err() == nil {
		following, replace := context.WithCancel(ctx)
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			w.follow(following)
		}()
		select {
		case <-ctx.Done():
		case <-w.configured:
		}
		replace()
		<-ended
	}
}

func (w *watcher) follow(ctx context.Context) {
	configuration, err := configurations.Read(ctx, w.store.db)
	reached := func(phase filewatch.Phase, err error) {
		w.report(ctx, func(status *filewatch.Status) {
			status.Revision, status.Phase, status.Error = configuration.Revision(), phase, ""
			if err != nil {
				status.Error = err.Error()
			}
		})
	}
	if err == nil {
		trigger, enabled := configuration.Trigger()
		if !enabled {
			reached(filewatch.Disabled, nil)
			return
		}
		err = w.watch(ctx, configuration.Revision(), trigger, func() { reached(filewatch.Watching, nil) })
	}
	// A replaced revision has nothing left to report.
	if ctx.Err() == nil && !errors.Is(err, filewatch.ErrRevision) {
		reached(filewatch.Failed, err)
	}
}

// watch retains what Runtime observes until the subscription ends.
func (w *watcher) watch(ctx context.Context, revision int64, trigger filewatch.Trigger, opened func()) error {
	draft := trigger.Draft()
	calling, err := w.setup.Background(ctx)
	if err != nil {
		return err
	}
	if err := w.reachable(calling, draft); err != nil {
		return err
	}
	_, events, err := w.setup.Runtime.WatchRuntime(calling, protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicWorkspace, WatchID: uuid.NewString(), WorkspaceID: draft.WorkspaceID, Paths: draft.Paths}},
	})
	if err != nil {
		return err
	}
	opened()
	for event, err := range events {
		if err != nil {
			return err
		}
		kind, paths := filewatch.Resync, draft.Paths
		if event.Invalidate != nil && len(event.Invalidate.ChangedPaths) != 0 {
			kind, paths = filewatch.Changed, trigger.Affected(event.Invalidate.ChangedPaths)
		}
		if len(paths) == 0 {
			continue
		}
		invocation, err := w.setup.BackgroundInvocation()
		if err != nil {
			return err
		}
		observation, err := filewatch.NewObservation(filewatch.Event{Capture: filewatch.Capture{
			Revision: revision, Kind: kind, Paths: paths, ObservedAt: time.Now(), Trigger: draft, Invocation: invocation,
		}})
		if err == nil {
			err = w.store.capture(ctx, observation)
		}
		if err != nil {
			return err
		}
		w.captured.raise()
		w.announce(ctx)
	}
	return io.ErrUnexpectedEOF
}

func (w *watcher) reachable(ctx context.Context, trigger filewatch.Draft) error {
	workspace, err := w.setup.Runtime.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: trigger.WorkspaceID}})
	if err != nil {
		return err
	}
	if workspace.State != protocol.WorkspaceReady || workspace.Root.HostPath != trigger.Workspace {
		return fmt.Errorf("filewatch: %s is not available as the chosen workspace", trigger.Workspace)
	}
	if trigger.TargetSessionID != "" {
		_, err = w.target(ctx, trigger)
	}
	return err
}
