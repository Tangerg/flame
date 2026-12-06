package fileobservation

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

const observationDelay = 100 * time.Millisecond
const retryDelay = 500 * time.Millisecond

type pathRegistry interface {
	Add(string) error
	Remove(string) error
	WatchList() []string
	Close() error
}

type pathObservation struct {
	registry pathRegistry
	events   <-chan fsnotify.Event
	errors   <-chan error
}

type observerLifecycle struct {
	label     string
	fsw       pathObservation
	done      chan struct{}
	exited    chan struct{}
	closeOnce sync.Once
	closeErr  error
	stateMu   sync.Mutex
	report    func(error)
}

func newObserverLifecycle(label string, report func(error)) (*observerLifecycle, error) {
	if report == nil {
		return nil, fmt.Errorf("%s: outage reporter is required", label)
	}
	fsw, err := newPathObservation()
	if err != nil {
		return nil, fmt.Errorf("%s: create watcher: %w", label, err)
	}
	return &observerLifecycle{
		label:  label,
		report: report,
		fsw:    fsw,
		done:   make(chan struct{}),
		exited: make(chan struct{}),
	}, nil
}

func (o *observerLifecycle) run(reconcile func() error) {
	defer close(o.exited)
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("fileobservation: observer panicked", telemetry.Panic(recovered))
			o.report(errors.New("filesystem observation stopped after a defect"))
		}
	}()
	timer := time.NewTimer(observationDelay)
	timer.Stop()
	defer timer.Stop()
	var due <-chan time.Time
	schedule := func(delay time.Duration) {
		// A busy directory must still publish changes while hints are arriving.
		if due == nil {
			timer.Reset(delay)
			due = timer.C
		}
	}
	failing := false
	for {
		select {
		case <-o.done:
			return
		case _, ok := <-o.fsw.events:
			if !ok {
				o.report(errors.New("filesystem observation event channel closed"))
				return
			}
			schedule(observationDelay)
		case err, ok := <-o.fsw.errors:
			if !ok {
				o.report(errors.New("filesystem observation error channel closed"))
				return
			}
			if !errors.Is(err, fsnotify.ErrEventOverflow) {
				o.report(fmt.Errorf("filesystem observation failed: %w", err))
				return
			}
			schedule(observationDelay)
		case <-due:
			due = nil
			if err := reconcile(); err != nil {
				if !failing {
					o.report(err)
				}
				failing = true
				// A rename may precede rebuilding its watches and be the last hint.
				schedule(retryDelay)
				continue
			}
			failing = false
		}
	}
}

func (o *observerLifecycle) replacePaths(next map[string]struct{}) error {
	if _, err := ReplacePaths(o.fsw.registry, next); err != nil {
		return fmt.Errorf("%s: %w", o.label, err)
	}
	return nil
}

func ReplacePaths(registry pathRegistry, next map[string]struct{}) (bool, error) {
	// The backend removes watches when directories disappear. Its current
	// registration set must drive reconciliation so recreated paths are watched.
	watched := make(map[string]struct{})
	for _, directory := range registry.WatchList() {
		watched[directory] = struct{}{}
	}
	added := false
	for directory := range next {
		if _, present := watched[directory]; present {
			continue
		}
		if err := registry.Add(directory); err != nil {
			return added, fmt.Errorf("watch path %q: %w", directory, err)
		}
		added = true
	}
	for directory := range watched {
		if _, keep := next[directory]; keep {
			continue
		}
		if err := registry.Remove(directory); err != nil && !retiredWatch(err) {
			return added, fmt.Errorf("unwatch path %q: %w", directory, err)
		}
	}
	return added, nil
}

func (o *observerLifecycle) abort(cause error) error {
	if err := o.fsw.registry.Close(); err != nil {
		return errors.Join(cause, fmt.Errorf("%s: close failed watcher: %w", o.label, err))
	}
	return cause
}

func (o *observerLifecycle) closedLocked() bool {
	select {
	case <-o.done:
		return true
	default:
		return false
	}
}

func (o *observerLifecycle) Close() error {
	o.closeOnce.Do(func() {
		o.stateMu.Lock()
		close(o.done)
		o.stateMu.Unlock()
		<-o.exited
		if err := o.fsw.registry.Close(); err != nil {
			o.closeErr = fmt.Errorf("%s: close watcher: %w", o.label, err)
		}
	})
	return o.closeErr
}

// Linux may retire the kernel watch before fsnotify observes its deletion, so
// Remove reports EINVAL for a watch that is already gone.
func retiredWatch(err error) bool {
	return errors.Is(err, fsnotify.ErrNonExistentWatch) || errors.Is(err, os.ErrNotExist) ||
		runtime.GOOS == "linux" && errors.Is(err, syscall.EINVAL)
}
