package fileobservation

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type ChildFileTarget struct {
	Path       string
	Boundary   string
	FileName   string
	MaxEntries int
	MaxBytes   int64
}

func WatchChildFiles(targets []ChildFileTarget, notify func(), fail func(error)) (io.Closer, error) {
	if notify == nil {
		return nil, errors.New("observe child files: change notifier is required")
	}
	canonical, err := canonicalChildFileTargets(targets)
	if err != nil {
		return nil, err
	}
	if len(canonical) == 0 {
		return nopWatch{}, nil
	}
	watcher, err := startObservation("observe child files", canonical, func(candidate childFileTarget) string {
		return candidate.physicalBoundary
	}, fail, func(lifecycle *observerLifecycle, roots *observationRoots) *childFileWatch {
		return &childFileWatch{
			observerLifecycle: lifecycle,
			targets:           canonical,
			notify:            notify,
			baselines:         make([]childFileSnapshot, len(canonical)),
			roots:             roots,
		}
	})
	if err != nil {
		return nil, err
	}
	return watcher, nil
}

type childFileTarget struct {
	path             string
	physicalBoundary string
	fileName         string
	maxEntries       int
	maxBytes         int64
}

func canonicalChildFileTargets(targets []ChildFileTarget) ([]childFileTarget, error) {
	return canonicalTargetSet(targets, canonicalChildFileTarget)
}

func canonicalChildFileTarget(index int, candidate ChildFileTarget) (childFileTarget, error) {
	if candidate.Path == "" || !filepath.IsAbs(candidate.Path) {
		return childFileTarget{}, fmt.Errorf("observe child files: target %d path must be absolute", index)
	}
	if candidate.FileName == "" || filepath.Base(candidate.FileName) != candidate.FileName {
		return childFileTarget{}, fmt.Errorf("observe child files: target %d filename must be one path element", index)
	}
	if candidate.MaxEntries <= 0 {
		return childFileTarget{}, fmt.Errorf("observe child files: target %d entry limit must be positive", index)
	}
	if candidate.MaxBytes <= 0 {
		return childFileTarget{}, fmt.Errorf("observe child files: target %d byte limit must be positive", index)
	}
	boundary, err := resolveObservationBoundary(index, candidate.Boundary)
	if err != nil {
		return childFileTarget{}, err
	}
	return childFileTarget{
		path: filepath.Clean(candidate.Path), physicalBoundary: boundary,
		fileName: candidate.FileName, maxEntries: candidate.MaxEntries, maxBytes: candidate.MaxBytes,
	}, nil
}

type childFileSnapshot struct {
	files    map[string]fingerprint
	overflow bool
}

type childFileWatch struct {
	*observerLifecycle
	targets   []childFileTarget
	notify    func()
	baselines []childFileSnapshot
	roots     *observationRoots
}

func (t *childFileWatch) observe(pass reconcilePass) (bool, error) {
	paths := make(map[string]struct{})
	next := make([]childFileSnapshot, len(t.targets))
	var changed bool
	for index, candidate := range t.targets {
		state, err := scanChildFiles(candidate, t.roots, paths)
		if err != nil {
			return false, err
		}
		next[index] = state
		changed = changed || pass == observedPass && !state.equal(t.baselines[index])
	}
	added, err := t.replacePaths(paths)
	if err != nil {
		return false, err
	}
	t.baselines = next
	if changed {
		t.notify()
	}
	return added, nil
}

func scanChildFiles(candidate childFileTarget, roots *observationRoots, paths map[string]struct{}) (childFileSnapshot, error) {
	physical, err := resolveObservationPath(candidate.path, candidate.physicalBoundary, paths)
	if err != nil {
		return childFileSnapshot{}, fmt.Errorf("observe child files: resolve %q: %w", candidate.path, err)
	}
	observed, inside, err := roots.access(candidate.physicalBoundary, physical)
	if err != nil {
		return childFileSnapshot{}, fmt.Errorf("observe child files: confine %q: %w", candidate.path, err)
	}
	if !inside {
		return childFileSnapshot{}, nil
	}
	info, err := observed.stat()
	if errors.Is(err, os.ErrNotExist) {
		return childFileSnapshot{}, nil
	}
	if err != nil {
		return childFileSnapshot{}, fmt.Errorf("observe child files: inspect %q: %w", physical, err)
	}
	if !info.IsDir() {
		return childFileSnapshot{}, nil
	}
	return scanChildFileDirectory(candidate, physical, observed, info, roots, paths)
}

func scanChildFileDirectory(
	candidate childFileTarget,
	physical string,
	directory observedName,
	info os.FileInfo,
	roots *observationRoots,
	paths map[string]struct{},
) (childFileSnapshot, error) {
	entries, overflow, err := readChildFileEntries(directory, info, candidate.maxEntries)
	if err != nil {
		return childFileSnapshot{}, fmt.Errorf("observe child files: scan %q: %w", physical, err)
	}
	snapshot := childFileSnapshot{files: make(map[string]fingerprint), overflow: overflow}
	paths[physical] = struct{}{}
	if overflow {
		return snapshot, nil
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		paths[filepath.Join(physical, entry.Name())] = struct{}{}
		relative := filepath.Join(entry.Name(), candidate.fileName)
		logical, observed, present, err := observeImmediateChildFile(candidate, physical, directory.child(relative), relative, roots, paths)
		if err != nil {
			return childFileSnapshot{}, err
		}
		if !present {
			continue
		}
		snapshot.files[logical] = observed
	}
	return snapshot, nil
}

func observeImmediateChildFile(
	candidate childFileTarget,
	directory string,
	match observedName,
	relative string,
	roots *observationRoots,
	paths map[string]struct{},
) (string, fingerprint, bool, error) {
	path := filepath.Join(directory, relative)
	matched, err := match.lstat()
	if errors.Is(err, os.ErrNotExist) {
		return "", fingerprint{}, false, nil
	}
	if err != nil {
		return "", fingerprint{}, false, fmt.Errorf("observe child files: inspect %q: %w", path, err)
	}
	if matched.IsDir() {
		return "", fingerprint{}, false, nil
	}
	logical := filepath.Join(candidate.path, relative)
	observed, err := fingerprintChildFile(
		logical, path, candidate.physicalBoundary, candidate.maxBytes, roots, paths,
	)
	if err != nil {
		return "", fingerprint{}, false, err
	}
	return logical, observed, true, nil
}

func readChildFileEntries(
	observed observedName,
	info os.FileInfo,
	maxEntries int,
) ([]os.DirEntry, bool, error) {
	directory, _, err := observed.openDirectory(info)
	if err != nil {
		return nil, false, err
	}
	entries, readErr := directory.ReadDir(maxEntries + 1)
	if errors.Is(readErr, io.EOF) {
		readErr = nil
	}
	closeErr := directory.Close()
	if readErr != nil || closeErr != nil {
		return nil, false, errors.Join(readErr, closeErr)
	}
	if len(entries) > maxEntries {
		return nil, true, nil
	}
	slices.SortFunc(entries, func(left, right os.DirEntry) int {
		return strings.Compare(left.Name(), right.Name())
	})
	return entries, false, nil
}

func fingerprintChildFile(
	logical, physical, boundary string,
	maxBytes int64,
	roots *observationRoots,
	paths map[string]struct{},
) (fingerprint, error) {
	resolved, err := resolveObservationPath(physical, boundary, paths)
	if err != nil {
		return fingerprint{}, fmt.Errorf("observe child files: resolve file %q: %w", logical, err)
	}
	observed, inside, err := roots.access(boundary, resolved)
	if err != nil {
		return fingerprint{}, fmt.Errorf("observe child files: confine file %q: %w", logical, err)
	}
	if !inside {
		return fingerprint{}, nil
	}
	encoder := newFingerprintEncoder()
	encoder.field(fingerprintFieldLogicalPath, logical)
	encoder.field(fingerprintFieldPhysicalPath, resolved)
	info, err := observed.stat()
	if errors.Is(err, os.ErrNotExist) {
		encoder.state(fingerprintStateMissingTarget)
		return encoder.sum(), nil
	}
	if err != nil {
		return fingerprint{}, fmt.Errorf("observe child files: inspect file %q: %w", logical, err)
	}
	if !info.Mode().IsRegular() {
		encoder.fileInfo(fingerprintFieldChildInfo, info)
		return encoder.sum(), nil
	}
	paths[resolved] = struct{}{}
	if info.Size() > maxBytes {
		encoder.fileInfo(fingerprintFieldChildInfo, info)
		encoder.state(fingerprintStateTooLarge)
		return encoder.sum(), nil
	}
	if err := encoder.fileContent(observed, info, maxBytes); err != nil {
		return fingerprint{}, fmt.Errorf("observe child files: read %q: %w", logical, err)
	}
	return encoder.sum(), nil
}

func (t *childFileWatch) Close() error {
	return errors.Join(t.observerLifecycle.Close(), t.roots.Close())
}

func (s childFileSnapshot) equal(other childFileSnapshot) bool {
	return s.overflow == other.overflow && maps.Equal(s.files, other.files)
}
