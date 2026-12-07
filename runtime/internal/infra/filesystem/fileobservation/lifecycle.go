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

// PathWatcher registers individual filesystem inputs. Hints can name the registered
// directory itself or a changed child, depending on the platform.
type PathWatcher struct {
	registry pathRegistry
	Events   <-chan fsnotify.Event
	Errors   <-chan error
}

type observerLifecycle struct {
	label     string
	fsw       PathWatcher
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
	fsw, err := NewPathWatcher()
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
		case event, ok := <-o.fsw.Events:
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
		case err, ok := <-o.fsw.Errors:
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
	added, err := o.fsw.Replace(next)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", o.label, err)
	}
	return added, nil
}

// Replace binds the sampled paths and returns names that must be sampled again
// because they were previously unwatched or disappeared before registration.
func (w PathWatcher) Replace(next map[string]struct{}) ([]string, error) {
	// The backend removes watches when paths disappear. Its current
	// registration set must drive reconciliation so recreated paths are watched.
	watched := make(map[string]struct{})
	for _, path := range w.registry.WatchList() {
		watched[path] = struct{}{}
	}
	var added []string
	for path := range next {
		if _, present := watched[path]; present {
			continue
		}
		// An entry can disappear between sampling and registration. Its parent
		// is an input too. Resample this path to bind the surviving ancestor.
		if err := w.registry.Add(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return added, fmt.Errorf("watch path %q: %w", path, err)
		}
		added = append(added, path)
	}
	for path := range watched {
		if _, keep := next[path]; keep {
			continue
		}
		if err := w.registry.Remove(path); err != nil && !retiredWatch(err) {
			return added, fmt.Errorf("unwatch path %q: %w", path, err)
		}
	}
	return added, nil
}

func (w PathWatcher) Close() error { return w.registry.Close() }

func (o *observerLifecycle) abort(cause error) error {
	if err := o.fsw.Close(); err != nil {
		return errors.Join(cause, fmt.Errorf("%s: close failed watcher: %w", o.label, err))
	}
	return cause
}

func (o *observerLifecycle) Close() error {
	o.closeOnce.Do(func() {
		close(o.done)
		<-o.exited
		if err := o.fsw.Close(); err != nil {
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
