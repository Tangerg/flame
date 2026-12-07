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
	fail      func(error)
}

func newObserverLifecycle(label string, fail func(error)) (*observerLifecycle, error) {
	if fail == nil {
		return nil, fmt.Errorf("%s: terminal error reporter is required", label)
	}
	fsw, err := newPathObservation()
	if err != nil {
		return nil, fmt.Errorf("%s: create watcher: %w", label, err)
	}
	return &observerLifecycle{
		label:  label,
		fail:   fail,
		fsw:    fsw,
		done:   make(chan struct{}),
		exited: make(chan struct{}),
	}, nil
}

func (o *observerLifecycle) run(reconcile func(map[string]struct{}) ([]string, error)) {
	defer close(o.exited)
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("fileobservation: observer panicked", telemetry.Panic(recovered))
			o.fail(errors.New("filesystem observation stopped after a defect"))
		}
	}()
	timer := time.NewTimer(observationDelay)
	timer.Stop()
	defer timer.Stop()
	var due <-chan time.Time
	schedule := func() {
		// A busy directory must still publish changes while hints are arriving.
		if due == nil {
			timer.Reset(observationDelay)
			due = timer.C
		}
	}
	// A nil set requires a full sample. The baseline preceded registration.
	var pending map[string]struct{}
	schedule()
	for {
		select {
		case <-o.done:
			return
		case event, ok := <-o.fsw.events:
			if !ok {
				o.fail(errors.New("filesystem observation event channel closed"))
				return
			}
			path := registrationPath(event)
			if path == "" {
				pending = nil
			} else if pending != nil {
				pending[path] = struct{}{}
			}
			schedule()
		case err, ok := <-o.fsw.errors:
			if !ok {
				o.fail(errors.New("filesystem observation error channel closed"))
				return
			}
			if !errors.Is(err, fsnotify.ErrEventOverflow) {
				o.fail(fmt.Errorf("filesystem observation failed: %w", err))
				return
			}
			pending = nil
			schedule()
		case <-due:
			due = nil
			select {
			case <-o.done:
				return
			default:
			}
			added, err := reconcile(pending)
			if err != nil {
				o.fail(err)
				return
			}
			pending = make(map[string]struct{}, len(added))
			for _, path := range added {
				pending[path] = struct{}{}
			}
			if len(pending) != 0 {
				schedule()
			}
		}
	}
}

func (o *observerLifecycle) replacePaths(next map[string]struct{}) ([]string, error) {
	added, err := ReplacePaths(o.fsw.registry, next)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", o.label, err)
	}
	return added, nil
}

func ReplacePaths(registry pathRegistry, next map[string]struct{}) ([]string, error) {
	// The backend removes watches when directories disappear. Its current
	// registration set must drive reconciliation so recreated paths are watched.
	watched := make(map[string]struct{})
	for _, directory := range registry.WatchList() {
		watched[directory] = struct{}{}
	}
	var added []string
	for directory := range next {
		if _, present := watched[directory]; present {
			continue
		}
		if err := registry.Add(directory); err != nil {
			return added, fmt.Errorf("watch path %q: %w", directory, err)
		}
		added = append(added, directory)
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

func (o *observerLifecycle) Close() error {
	o.closeOnce.Do(func() {
		close(o.done)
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
