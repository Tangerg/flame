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

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
)

type ChildFileTarget struct {
	Path       string
	Boundary   string
	FileName   string
	MaxEntries int
	MaxBytes   int64
}

func WatchChildFiles(targets []ChildFileTarget, notify func(), report func(error)) (io.Closer, error) {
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
	}, report, func(lifecycle *observerLifecycle, roots *observationRoots) *childFileWatch {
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
	boundary, err := resolveChildFileBoundary(index, candidate.Boundary)
	if err != nil {
		return childFileTarget{}, err
	}
	return childFileTarget{
		path: filepath.Clean(candidate.Path), physicalBoundary: boundary,
		fileName: candidate.FileName, maxEntries: candidate.MaxEntries, maxBytes: candidate.MaxBytes,
	}, nil
}

func resolveChildFileBoundary(index int, boundary string) (string, error) {
	if boundary == "" {
		return "", nil
	}
	if !filepath.IsAbs(boundary) {
		return "", fmt.Errorf("observe child files: target %d boundary must be absolute", index)
	}
	resolved, err := filesystem.ResolvePath("", boundary)
	if err != nil {
		return "", fmt.Errorf("observe child files: resolve target %d boundary: %w", index, err)
	}
	return resolved, nil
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

func (t *childFileWatch) observe(pass reconcilePass) error {
	t.stateMu.Lock()
	if t.closedLocked() {
		t.stateMu.Unlock()
		return nil
	}
	directories := make(map[string]struct{})
	next := make([]childFileSnapshot, len(t.targets))
	var changed bool
	for index, candidate := range t.targets {
		state, watched, err := scanChildFiles(candidate, t.roots)
		if err != nil {
			t.stateMu.Unlock()
			return err
		}
		for _, directory := range watched {
			directories[directory] = struct{}{}
		}
		next[index] = state
		changed = changed || pass == observedPass && !state.equal(t.baselines[index])
	}
	if err := t.replacePaths(directories); err != nil {
		t.stateMu.Unlock()
		return err
	}
	t.baselines = next
	t.stateMu.Unlock()
	if changed {
		t.notify()
	}
	return nil
}

func scanChildFiles(candidate childFileTarget, roots *observationRoots) (childFileSnapshot, []string, error) {
	physical, info, watchedPaths, err := resolveChildFileRoot(candidate, roots)
	if err != nil {
		return childFileSnapshot{}, nil, err
	}
	if info == nil {
		return childFileSnapshot{}, watchedPaths, nil
	}
	snapshot, children, err := scanChildFileDirectory(candidate, physical, info, roots)
	if err != nil {
		return childFileSnapshot{}, nil, err
	}
	watchedPaths = append(watchedPaths, children...)
	logicalParent, err := childFileLogicalParent(candidate.path, physical)
	if err != nil {
		return childFileSnapshot{}, nil, err
	}
	if logicalParent != "" {
		watchedPaths = append(watchedPaths, logicalParent)
	}
	return snapshot, watchedPaths, nil
}

func resolveChildFileRoot(
	candidate childFileTarget,
	roots *observationRoots,
) (string, os.FileInfo, []string, error) {
	physical, err := filesystem.ResolvePath("", candidate.path)
	if err != nil {
		return "", nil, nil, fmt.Errorf("observe child files: resolve %q: %w", candidate.path, err)
	}
	observed, inside, err := roots.access(candidate.physicalBoundary, physical)
	if err != nil {
		return "", nil, nil, fmt.Errorf("observe child files: confine %q: %w", candidate.path, err)
	}
	if !inside {
		directory, directoryErr := nearestExistingDirectory(filepath.Dir(candidate.path))
		return "", nil, []string{directory}, directoryErr
	}
	info, err := observed.stat()
	if errors.Is(err, os.ErrNotExist) {
		directory, directoryErr := nearestExistingDirectory(filepath.Dir(physical))
		return "", nil, []string{directory}, directoryErr
	}
	if err != nil {
		return "", nil, nil, fmt.Errorf("observe child files: inspect %q: %w", physical, err)
	}
	if !info.IsDir() {
		directory, directoryErr := nearestExistingDirectory(filepath.Dir(physical))
		return "", nil, []string{directory}, directoryErr
	}
	return physical, info, nil, nil
}

func scanChildFileDirectory(
	candidate childFileTarget,
	physical string,
	info os.FileInfo,
	roots *observationRoots,
) (childFileSnapshot, []string, error) {
	entries, overflow, err := readChildFileEntries(
		roots, candidate.physicalBoundary, physical, info, candidate.maxEntries,
	)
	if err != nil {
		return childFileSnapshot{}, nil, fmt.Errorf("observe child files: scan %q: %w", physical, err)
	}
	snapshot := childFileSnapshot{files: make(map[string]fingerprint), overflow: overflow}
	watchedPaths := []string{physical}
	if overflow {
		return snapshot, watchedPaths, nil
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		watchedPaths = append(watchedPaths, filepath.Join(physical, entry.Name()))
		relative := filepath.Join(entry.Name(), candidate.fileName)
		logical, observed, present, err := observeImmediateChildFile(candidate, physical, relative, roots)
		if err != nil {
			return childFileSnapshot{}, nil, err
		}
		if !present {
			continue
		}
		snapshot.files[logical] = observed.fingerprint
		watchedPaths = append(watchedPaths, observed.dependencies...)
		if observed.physical == "" {
			continue
		}
		directory, err := nearestExistingDirectory(filepath.Dir(observed.physical))
		if err != nil {
			return childFileSnapshot{}, nil, err
		}
		watchedPaths = append(watchedPaths, directory)
	}
	return snapshot, watchedPaths, nil
}

func observeImmediateChildFile(
	candidate childFileTarget,
	directory string,
	relative string,
	roots *observationRoots,
) (string, observedPath, bool, error) {
	path := filepath.Join(directory, relative)
	match, inside, err := roots.access(candidate.physicalBoundary, path)
	if err != nil {
		return "", observedPath{}, false, fmt.Errorf("observe child files: confine %q: %w", path, err)
	}
	if !inside {
		return "", observedPath{}, false, nil
	}
	matched, err := match.lstat()
	if errors.Is(err, os.ErrNotExist) {
		return "", observedPath{}, false, nil
	}
	if err != nil {
		return "", observedPath{}, false, fmt.Errorf("observe child files: inspect %q: %w", path, err)
	}
	if matched.IsDir() {
		return "", observedPath{}, false, nil
	}
	logical := filepath.Join(candidate.path, relative)
	observed, err := fingerprintChildFile(
		logical, path, candidate.physicalBoundary, candidate.maxBytes, roots,
	)
	if err != nil {
		return "", observedPath{}, false, err
	}
	return logical, observed, true, nil
}

func childFileLogicalParent(logical, physical string) (string, error) {
	if logical == physical {
		return "", nil
	}
	return nearestExistingDirectory(filepath.Dir(logical))
}

func readChildFileEntries(
	roots *observationRoots,
	boundary, path string,
	info os.FileInfo,
	maxEntries int,
) ([]os.DirEntry, bool, error) {
	observed, inside, err := roots.access(boundary, path)
	if err != nil {
		return nil, false, err
	}
	if !inside {
		return nil, false, errors.New("child file directory is outside its observation boundary")
	}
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
) (observedPath, error) {
	resolved, err := filesystem.ResolvePath("", physical)
	if err != nil {
		return observedPath{}, fmt.Errorf("observe child files: resolve file %q: %w", logical, err)
	}
	return fingerprintResolvedChildFile(logical, resolved, boundary, maxBytes, roots)
}

func fingerprintResolvedChildFile(
	logical, resolved, boundary string,
	maxBytes int64,
	roots *observationRoots,
) (observedPath, error) {
	observed, inside, err := roots.access(boundary, resolved)
	if err != nil {
		return observedPath{}, fmt.Errorf("observe child files: confine file %q: %w", logical, err)
	}
	if !inside {
		return observedPath{}, nil
	}
	info, err := observed.stat()
	if errors.Is(err, os.ErrNotExist) {
		encoder := newFingerprintEncoder()
		encoder.field(fingerprintFieldLogicalPath, logical)
		encoder.field(fingerprintFieldPhysicalPath, resolved)
		encoder.state(fingerprintStateMissingTarget)
		return observedPath{fingerprint: encoder.sum(), physical: resolved}, nil
	}
	if err != nil {
		return observedPath{}, fmt.Errorf("observe child files: inspect file %q: %w", logical, err)
	}
	if !info.Mode().IsRegular() {
		encoder := newFingerprintEncoder()
		encoder.field(fingerprintFieldLogicalPath, logical)
		encoder.field(fingerprintFieldPhysicalPath, resolved)
		encoder.fileInfo(fingerprintFieldChildInfo, info)
		return observedPath{fingerprint: encoder.sum(), physical: resolved}, nil
	}
	if info.Size() > maxBytes {
		encoder := newFingerprintEncoder()
		encoder.field(fingerprintFieldLogicalPath, logical)
		encoder.field(fingerprintFieldPhysicalPath, resolved)
		encoder.fileInfo(fingerprintFieldChildInfo, info)
		encoder.state(fingerprintStateTooLarge)
		return observedPath{fingerprint: encoder.sum(), physical: resolved, dependencies: []string{resolved}}, nil
	}
	file, opened, err := observed.openFile(info, maxBytes)
	if err != nil {
		return observedPath{}, fmt.Errorf("observe child files: open %q: %w", logical, err)
	}
	encoder := newFingerprintEncoder()
	encoder.field(fingerprintFieldLogicalPath, logical)
	encoder.field(fingerprintFieldPhysicalPath, resolved)
	copyErr := encoder.content(file, opened.Size())
	versionErr := verifyObservedFileVersion(observed, file, opened)
	closeErr := file.Close()
	if copyErr != nil || versionErr != nil || closeErr != nil {
		return observedPath{}, fmt.Errorf("observe child files: read %q: %w", logical, errors.Join(copyErr, versionErr, closeErr))
	}
	return observedPath{fingerprint: encoder.sum(), physical: resolved, dependencies: []string{resolved}}, nil
}

func (t *childFileWatch) Close() error {
	return errors.Join(t.observerLifecycle.Close(), t.roots.Close())
}

func (s childFileSnapshot) equal(other childFileSnapshot) bool {
	return s.overflow == other.overflow && maps.Equal(s.files, other.files)
}
