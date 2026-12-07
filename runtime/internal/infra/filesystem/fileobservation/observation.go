package fileobservation

import (
	"errors"
	"fmt"
	"io"
	"maps"
)

type snapshotSource[S any] struct {
	key      string
	boundary string
	read     func(*observationRoots, map[string]struct{}) (S, error)

	snapshot S
	paths    map[string]struct{}
}

type observation[S any] struct {
	*observerLifecycle
	roots   *observationRoots
	sources []snapshotSource[S]
	equal   func(S, S) bool
	notify  func([]string)
}

func startObservation[S any](
	label string,
	sources []snapshotSource[S],
	equal func(S, S) bool,
	notify func([]string),
	fail func(error),
) (io.Closer, error) {
	if len(sources) == 0 {
		return nopWatch{}, nil
	}
	boundaries := make([]string, 0, len(sources))
	for _, source := range sources {
		boundaries = append(boundaries, source.boundary)
	}
	roots, err := openObservationRoots(boundaries)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	lifecycle, err := newObserverLifecycle(label, fail)
	if err != nil {
		return nil, errors.Join(err, roots.Close())
	}
	w := &observation[S]{observerLifecycle: lifecycle, roots: roots, sources: sources, equal: equal, notify: notify}
	if _, err := w.reconcile(nil, false); err != nil {
		return nil, errors.Join(lifecycle.abort(err), roots.Close())
	}
	go lifecycle.run(func(paths map[string]struct{}) ([]string, error) { return w.reconcile(paths, true) })
	return w, nil
}

func (w *observation[S]) reconcile(paths map[string]struct{}, publish bool) ([]string, error) {
	var changed []string
	keys := make(map[string]struct{})
	var sampled bool
	for i := range w.sources {
		source := &w.sources[i]
		if paths != nil && !pathsIntersect(source.paths, paths) {
			continue
		}
		sampled = true
		dependencies := make(map[string]struct{})
		snapshot, err := source.read(w.roots, dependencies)
		if err != nil {
			return nil, err
		}
		if _, seen := keys[source.key]; publish && !seen && !w.equal(source.snapshot, snapshot) {
			keys[source.key] = struct{}{}
			changed = append(changed, source.key)
		}
		source.snapshot = snapshot
		source.paths = dependencies
	}
	if !sampled {
		return nil, nil
	}
	watching := make(map[string]struct{})
	for _, source := range w.sources {
		maps.Copy(watching, source.paths)
	}
	added, err := w.replacePaths(watching)
	if err != nil {
		return nil, err
	}
	if len(changed) != 0 {
		w.notify(changed)
	}
	return added, nil
}

func pathsIntersect(watched, changed map[string]struct{}) bool {
	for path := range changed {
		if _, ok := watched[path]; ok {
			return true
		}
	}
	return false
}

func (w *observation[S]) Close() error {
	return errors.Join(w.observerLifecycle.Close(), w.roots.Close())
}
