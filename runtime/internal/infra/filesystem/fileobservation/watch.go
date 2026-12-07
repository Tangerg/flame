package fileobservation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Target struct {
	Key        string
	Path       string
	Boundary   string
	MaxBytes   int64
	MaxEntries int
}

// Failure ends observation. Callbacks must return promptly and must not call
// Close, which waits for them.
func Watch(targets []Target, notify func([]string), fail func(error)) (io.Closer, error) {
	if notify == nil {
		return nil, errors.New("observe files: change notifier is required")
	}
	canonical, err := canonicalTargets(targets)
	if err != nil {
		return nil, err
	}
	if len(canonical) == 0 {
		return nopWatch{}, nil
	}
	watcher, err := startObservation("observe files", canonical, func(candidate target) string {
		return candidate.physicalBoundary
	}, fail, func(lifecycle *observerLifecycle, roots *observationRoots) *watch {
		return &watch{
			observerLifecycle: lifecycle,
			targets:           canonical,
			notify:            notify,
			fingerprints:      make([]fingerprint, len(canonical)),
			roots:             roots,
		}
	})
	if err != nil {
		return nil, err
	}
	return watcher, nil
}

type target struct {
	key              string
	path             string
	physicalBoundary string
	maxBytes         int64
	maxEntries       int
}

// The initial pass gives later filesystem events a baseline without publishing it.
type reconcilePass int

const (
	baselinePass reconcilePass = iota
	observedPass
)

type baselineWatch interface {
	observe(reconcilePass) (bool, error)
}

func startObservation[T any, W baselineWatch](
	label string,
	canonical []T,
	boundary func(T) string,
	fail func(error),
	assemble func(*observerLifecycle, *observationRoots) W,
) (W, error) {
	var zero W
	boundaries := make([]string, len(canonical))
	for index, candidate := range canonical {
		boundaries[index] = boundary(candidate)
	}
	roots, err := openObservationRoots(boundaries)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", label, err)
	}
	lifecycle, err := newObserverLifecycle(label, fail)
	if err != nil {
		return zero, errors.Join(err, roots.Close())
	}
	w := assemble(lifecycle, roots)
	if _, err := w.observe(baselinePass); err != nil {
		return zero, errors.Join(lifecycle.abort(err), roots.Close())
	}
	go lifecycle.run(func() (bool, error) { return w.observe(observedPass) })
	return w, nil
}

func canonicalTargetSet[In any, Out comparable](targets []In, one func(int, In) (Out, error)) ([]Out, error) {
	out := make([]Out, 0, len(targets))
	seen := make(map[Out]struct{}, len(targets))
	for index, candidate := range targets {
		canonical, err := one(index, candidate)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seen[canonical]; duplicate {
			continue
		}
		seen[canonical] = struct{}{}
		out = append(out, canonical)
	}
	return out, nil
}

func canonicalTargets(targets []Target) ([]target, error) {
	return canonicalTargetSet(targets, canonicalTarget)
}

func canonicalTarget(index int, candidate Target) (target, error) {
	if candidate.Key == "" {
		return target{}, fmt.Errorf("observe files: target %d key is required", index)
	}
	if candidate.Path == "" || !filepath.IsAbs(candidate.Path) {
		return target{}, fmt.Errorf("observe files: target %d path must be absolute", index)
	}
	if candidate.MaxBytes <= 0 {
		return target{}, fmt.Errorf("observe files: target %d byte limit must be positive", index)
	}
	if candidate.MaxEntries < 0 {
		return target{}, fmt.Errorf("observe files: target %d entry limit must not be negative", index)
	}
	boundary, err := resolveObservationBoundary(index, candidate.Boundary)
	if err != nil {
		return target{}, err
	}
	return target{
		key: candidate.Key, path: filepath.Clean(candidate.Path),
		physicalBoundary: boundary, maxBytes: candidate.MaxBytes, maxEntries: candidate.MaxEntries,
	}, nil
}

type watch struct {
	*observerLifecycle
	targets []target
	notify  func([]string)
	roots   *observationRoots

	fingerprints []fingerprint
}

func (w *watch) observe(pass reconcilePass) (bool, error) {
	paths := make(map[string]struct{})
	next := make([]fingerprint, len(w.targets))
	changedKeys := make([]string, 0, len(w.targets))
	for index, candidate := range w.targets {
		observed, err := fingerprintOf(candidate, w.roots, paths)
		if err != nil {
			return false, err
		}
		next[index] = observed
		if pass == observedPass && next[index] != w.fingerprints[index] && !slices.Contains(changedKeys, candidate.key) {
			changedKeys = append(changedKeys, candidate.key)
		}
	}
	added, err := w.replacePaths(paths)
	if err != nil {
		return false, err
	}
	w.fingerprints = next
	if len(changedKeys) > 0 {
		w.notify(changedKeys)
	}
	return added, nil
}

func fingerprintOf(candidate target, roots *observationRoots, paths map[string]struct{}) (fingerprint, error) {
	encoder := newFingerprintEncoder()
	encoder.field(fingerprintFieldLogicalPath, candidate.path)
	physical, err := resolveObservationPath(candidate.path, candidate.physicalBoundary, paths)
	if err != nil {
		return fingerprint{}, fmt.Errorf("observe files: resolve %q: %w", candidate.path, err)
	}
	observed, inside, err := roots.access(candidate.physicalBoundary, physical)
	if err != nil {
		return fingerprint{}, fmt.Errorf("observe files: confine %q: %w", candidate.path, err)
	}
	encoder.field(fingerprintFieldPhysicalPath, physical)
	if !inside {
		encoder.state(fingerprintStateOutsideBoundary)
		return encoder.sum(), nil
	}
	physicalInfo, err := observed.stat()
	if errors.Is(err, os.ErrNotExist) {
		encoder.state(fingerprintStateMissingTarget)
		return encoder.sum(), nil
	}
	if err != nil {
		return fingerprint{}, fmt.Errorf("observe files: inspect target %q: %w", physical, err)
	}
	encoder.fileInfo(fingerprintFieldPhysicalInfo, physicalInfo)
	if physicalInfo.Mode().IsRegular() {
		paths[physical] = struct{}{}
		if physicalInfo.Size() > candidate.maxBytes {
			encoder.state(fingerprintStateTooLarge)
		} else if err := encoder.fileContent(observed, physicalInfo, candidate.maxBytes); err != nil {
			return fingerprint{}, fmt.Errorf("observe files: read %q: %w", physical, err)
		}
		return encoder.sum(), nil
	}
	if physicalInfo.IsDir() && candidate.maxEntries > 0 {
		if err := fingerprintDirectory(encoder, observed, physical, physicalInfo, candidate.maxEntries, paths); err != nil {
			return fingerprint{}, err
		}
	}
	return encoder.sum(), nil
}

func fingerprintDirectory(encoder *fingerprintEncoder, observed observedName, physical string, info os.FileInfo, limit int, paths map[string]struct{}) (err error) {
	directory, _, err := observed.openDirectory(info)
	if err != nil {
		return fmt.Errorf("observe files: open directory: %w", err)
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	entries, err := directory.ReadDir(limit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("observe files: read directory: %w", err)
	}
	if len(entries) > limit {
		return fmt.Errorf("observe files: directory exceeds %d immediate entries", limit)
	}
	paths[physical] = struct{}{}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		info, err := observed.child(entry.Name()).lstat()
		if err != nil {
			return fmt.Errorf("observe files: inspect directory entry: %w", err)
		}
		encoder.field(fingerprintFieldLogicalPath, entry.Name())
		encoder.fileInfo(fingerprintFieldChildInfo, info)
		paths[metadataWatchPath(filepath.Join(physical, entry.Name()), info.Mode())] = struct{}{}
	}
	return nil
}

func (w *watch) Close() error {
	return errors.Join(w.observerLifecycle.Close(), w.roots.Close())
}

func NearestExistingDirectory(path string) (string, error) {
	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		switch {
		case err == nil && info.IsDir():
			return current, nil
		case err == nil:
			return "", fmt.Errorf("observe files: ancestor %q is not a directory", current)
		case !errors.Is(err, os.ErrNotExist):
			return "", fmt.Errorf("observe files: inspect ancestor %q: %w", current, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("observe files: no existing ancestor for %q", path)
		}
	}
}

type nopWatch struct{}

func (nopWatch) Close() error { return nil }
