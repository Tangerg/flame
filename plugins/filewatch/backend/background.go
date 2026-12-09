package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/google/uuid"
)

type observationNotice struct {
	event protocol.RuntimeEvent
	err   error
}

type observationStream struct {
	notices <-chan observationNotice
	cancel  context.CancelFunc
	done    <-chan struct{}
}

const triggerAdmissionTimeout = 30 * time.Second

func openStream(ctx context.Context, source *runHost, generation string, trigger filewatch.Trigger) (*observationStream, error) {
	lifetime, cancel := context.WithCancel(ctx)
	events, err := source.Watch(lifetime, generation, trigger)
	if err != nil {
		cancel()
		return nil, err
	}
	notices := make(chan observationNotice, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(notices)
		emit := func(value observationNotice) bool {
			select {
			case notices <- value:
				return true
			case <-lifetime.Done():
				return false
			}
		}
		for event, err := range events {
			if !emit(observationNotice{event: event, err: err}) || err != nil {
				return
			}
		}
		if lifetime.Err() == nil {
			emit(observationNotice{err: io.ErrUnexpectedEOF})
		}
	}()
	return &observationStream{notices: notices, cancel: cancel, done: done}, nil
}

func (s *observationStream) close() {
	if s != nil {
		s.cancel()
		<-s.done
	}
}

type watcher struct {
	mu           sync.Mutex
	status       filewatch.Status
	store        *store
	host         *runHost
	namespace    string
	target       framecall.Target
	contribution string
}

func newWatcher(store *store, host *runHost, namespace string, target framecall.Target, contribution string) *watcher {
	return &watcher{store: store, host: host, namespace: namespace, target: target, contribution: contribution, status: filewatch.Status{Phase: filewatch.Inactive}}
}

func (w *watcher) background(lifetime context.Context, release func() error) (*pluginmcp.Background, error) {
	return pluginmcp.NewBackground(lifetime, pluginmcp.BackgroundConfig{
		Prepare: func(ctx context.Context) error { return pluginstorage.BindRuntimeTarget(ctx, w.store.db, w.namespace) },
		Run:     w.run,
		Release: release,
	})
}

func (w *watcher) snapshot() filewatch.Status {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}

func (w *watcher) observationStatus(revision int64, phase filewatch.Phase, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.status.Revision, w.status.Phase, w.status.Error = revision, phase, ""
	if err != nil {
		w.status.Error = err.Error()
	}
}

func (w *watcher) dispatchStatus(err error) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	previous := w.status.DispatchError
	w.status.DispatchError = ""
	if err != nil {
		w.status.DispatchError = err.Error()
	}
	return previous != w.status.DispatchError
}

func (w *watcher) dispatchFailing() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status.DispatchError != ""
}

func (w *watcher) invocation() framecall.Invocation {
	return framecall.Invocation{ID: uuid.NewString(), Origin: extension.Automatic, Target: w.target}
}

const maxRetry = 30 * time.Second

// Configuration changes arrive as plugin data notices and dispatch progress as
// Run changes. Only a failed read or admission retries on a clock, because
// nothing announces that its cause cleared.
func (w *watcher) run(ctx context.Context) {
	loop := &observationLoop{watcher: w}
	defer w.observationStatus(0, filewatch.Inactive, nil)
	defer func() { loop.stream.close() }()
	configured, progressed := make(chan struct{}, 1), make(chan struct{}, 1)
	signal := func(changed chan struct{}) {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	go w.host.client.WatchRuntimeTopics(ctx, []protocol.RuntimeTopic{protocol.TopicPluginDataChanged, protocol.TopicRunsChanged}, func(event protocol.RuntimeEvent) {
		if event.Type != protocol.RuntimeRunsChanged {
			signal(configured)
		}
		if event.Type != protocol.RuntimePluginDataChanged {
			signal(progressed)
		}
	}, func(err error) {
		slog.WarnContext(ctx, "filewatch: watch Runtime changes", "error", err)
	})
	loop.refresh(ctx)
	w.reconcile(ctx)
	failures := 0
	var retry <-chan time.Time
	for {
		if !loop.stale && !w.dispatchFailing() {
			retry, failures = nil, 0
		} else if retry == nil {
			retry = time.After(min(time.Second<<min(failures, 5), maxRetry))
			failures++
		}
		select {
		case <-ctx.Done():
			return
		case <-configured:
			loop.refresh(ctx)
		case <-progressed:
			w.reconcile(ctx)
		case <-retry:
			retry = nil
			loop.refresh(ctx)
			w.reconcile(ctx)
		case notice, open := <-loop.notices:
			if !open {
				notice.err = io.ErrUnexpectedEOF
			}
			loop.observe(ctx, notice)
		}
	}
}

type observationLoop struct {
	watcher    *watcher
	stream     *observationStream
	notices    <-chan observationNotice
	current    filewatch.Configuration
	generation string
	cursor     filewatch.Cursor
	// stale means a failed read closed the stream, so the current revision
	// must be reopened rather than recognized as already watched.
	stale bool
}

func (l *observationLoop) fail(ctx context.Context, err error) {
	l.closeStream()
	l.watcher.observationStatus(l.current.Revision(), filewatch.Failed, err)
	l.watcher.notify(ctx)
}

func (l *observationLoop) closeStream() {
	l.stream.close()
	l.stream, l.notices = nil, nil
}

func (l *observationLoop) refresh(ctx context.Context) {
	configuration, err := l.watcher.store.configuration(ctx)
	if err != nil {
		l.stale = true
		l.fail(ctx, err)
		return
	}
	if !l.stale && configuration.Revision() == l.current.Revision() {
		return
	}
	l.stale = false
	l.closeStream()
	l.current = configuration
	trigger, enabled := l.current.Trigger()
	if !enabled {
		l.watcher.observationStatus(l.current.Revision(), filewatch.Disabled, nil)
		l.watcher.notify(ctx)
		return
	}
	l.generation = uuid.NewString()
	l.cursor, err = filewatch.NewCursor(l.generation)
	if err != nil {
		l.fail(ctx, err)
		return
	}
	invocation, err := pluginmcp.WithInvocation(ctx, l.watcher.invocation())
	if err == nil {
		l.stream, err = openStream(invocation, l.watcher.host, l.generation, trigger)
	}
	if err != nil {
		l.fail(ctx, err)
		return
	}
	l.notices = l.stream.notices
	l.watcher.observationStatus(l.current.Revision(), filewatch.Watching, nil)
	l.watcher.notify(ctx)
}

func (l *observationLoop) observe(ctx context.Context, notice observationNotice) {
	if notice.err != nil {
		l.fail(ctx, notice.err)
		return
	}
	position, err := l.cursor.Advance(notice.event.Sequence)
	if err != nil {
		l.fail(ctx, err)
		return
	}
	if position == filewatch.AlreadyObserved {
		return
	}
	observation, relevant, err := l.watcher.captureNotice(ctx, l.current, l.generation, notice.event, position == filewatch.ObservationGap)
	if err != nil || !relevant {
		if err != nil {
			l.fail(ctx, err)
		}
		return
	}
	inserted, err := l.watcher.store.capture(ctx, observation)
	if err != nil {
		if errors.Is(err, filewatch.ErrRevision) {
			l.refresh(ctx)
		} else {
			l.fail(ctx, err)
		}
		return
	}
	if inserted {
		l.watcher.notify(ctx)
		l.watcher.reconcile(ctx)
	}
}

func (w *watcher) captureNotice(ctx context.Context, configuration filewatch.Configuration, generation string, event protocol.RuntimeEvent, gap bool) (filewatch.Observation, bool, error) {
	trigger, enabled := configuration.Trigger()
	if !enabled {
		return filewatch.Observation{}, false, filewatch.ErrInvalid
	}
	draft := trigger.Draft()
	kind, paths := filewatch.Changed, event.Paths
	switch {
	case gap:
		kind, paths = filewatch.Resync, draft.Paths
	case event.Type == protocol.RuntimeResync:
		if !slices.Contains(event.Topics, protocol.TopicFilesChanged) || (len(event.WatchIDs) > 0 && !slices.Contains(event.WatchIDs, generation)) {
			return filewatch.Observation{}, false, nil
		}
		kind, paths = filewatch.Resync, draft.Paths
	case event.Type == protocol.RuntimeFilesChanged && event.WatchID == generation:
		if event.Workspace == nil || event.Workspace.Path != draft.Workspace {
			return filewatch.Observation{}, false, errors.New("filewatch: observation workspace differs from configured source")
		}
	default:
		return filewatch.Observation{}, false, nil
	}
	sessionID, err := identity.ParseOptionalSession(draft.TargetSessionID)
	if err != nil {
		return filewatch.Observation{}, false, err
	}
	var runID identity.RunID
	if sessionID.IsZero() {
		sessionID, err = identity.NewSession(uuid.NewString())
		if err != nil {
			return filewatch.Observation{}, false, err
		}
		runID, err = identity.NewRun(uuid.NewString())
		if err != nil {
			return filewatch.Observation{}, false, err
		}
	}
	capture := filewatch.Capture{Generation: generation, Sequence: event.Sequence, Revision: configuration.Revision(), Kind: kind, Paths: paths, ObservedAt: time.Now(), Trigger: draft, SessionID: sessionID, RunID: runID, Invocation: w.invocation()}
	if draft.CapturePartitions {
		read, cancel := context.WithTimeout(ctx, triggerAdmissionTimeout)
		defer cancel()
		read, err = pluginmcp.WithInvocation(read, capture.Invocation)
		if err != nil {
			return filewatch.Observation{}, false, err
		}
		capture.Partitions, err = w.host.readPartitions(read, draft)
		if err != nil {
			return filewatch.Observation{}, false, err
		}
	}
	observation, err := filewatch.NewObservation(capture)
	return observation, true, err
}

func (w *watcher) reconcile(ctx context.Context) {
	pending, err := w.store.pending(ctx)
	if err != nil {
		if w.dispatchStatus(err) {
			w.notify(ctx)
		}
		return
	}
	var failures error
	for _, observation := range pending {
		if ctx.Err() != nil {
			return
		}
		capture := observation.Capture()
		if capture.Invocation.Target != w.target {
			failures = errors.Join(failures, errors.New("filewatch: capture belongs to another installation"))
			continue
		}
		admission, cancel := context.WithTimeout(ctx, triggerAdmissionTimeout)
		admission, err := pluginmcp.WithInvocation(admission, capture.Invocation)
		if err == nil {
			var runID identity.RunID
			runID, err = w.host.Admit(admission, w.namespace, observation)
			if err == nil {
				err = w.store.recordAcceptedRun(admission, capture, runID)
			}
		}
		cancel()
		if err != nil {
			failures = errors.Join(failures, err)
		} else {
			w.notify(ctx)
		}
	}
	if w.dispatchStatus(failures) {
		w.notify(ctx)
	}
}

func (w *watcher) notify(ctx context.Context) {
	invocation, err := pluginmcp.WithInvocation(ctx, w.invocation())
	if err == nil {
		err = w.host.Notify(invocation, w.contribution)
	}
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "filewatch: read invalidation failed", "error", err)
	}
}
