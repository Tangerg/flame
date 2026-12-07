package fileobservation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type observationRoots struct {
	byBoundary map[string]*os.Root
	closeOnce  sync.Once
	closeErr   error
}

func resolveObservationBoundary(index int, boundary string) (string, error) {
	if boundary == "" {
		return "", nil
	}
	if !filepath.IsAbs(boundary) {
		return "", fmt.Errorf("observation target %d boundary must be absolute", index)
	}
	resolved, err := filesystem.ResolvePath("", boundary)
	if err != nil {
		return "", fmt.Errorf("resolve observation target %d boundary: %w", index, err)
	}
	return resolved, nil
}

func resolveObservationPath(path, boundary string, dependencies map[string]struct{}) (string, error) {
	physical, linkParents, err := filesystem.ResolvePathWithLinkParents("", path)
	if err != nil {
		return "", err
	}
	var anchor string
	if boundary != "" {
		anchor, err = NearestExistingDirectory(filepath.Dir(boundary))
		if err != nil {
			return "", err
		}
		dependencies[anchor] = struct{}{}
	}
	for _, parent := range append(linkParents, filepath.Dir(physical)) {
		if boundary != "" {
			inside, err := filesystem.ContainsPath(boundary, parent)
			if err != nil {
				return "", err
			}
			if !inside {
				continue
			}
		}
		current, err := NearestExistingDirectory(parent)
		if err != nil {
			return "", err
		}
		for {
			dependencies[current] = struct{}{}
			ancestor := filepath.Dir(current)
			if current == anchor || ancestor == current {
				break
			}
			current = ancestor
		}
	}
	return physical, nil
}

func openObservationRoots(boundaries []string) (_ *observationRoots, err error) {
	roots := &observationRoots{byBoundary: make(map[string]*os.Root)}
	defer func() {
		if err != nil {
			err = errors.Join(err, roots.Close())
		}
	}()
	for _, boundary := range boundaries {
		if boundary == "" || roots.byBoundary[boundary] != nil {
			continue
		}
		root, openErr := os.OpenRoot(boundary)
		if openErr != nil && !errors.Is(openErr, os.ErrNotExist) {
			return nil, fmt.Errorf("open observation boundary %q: %w", boundary, openErr)
		}
		roots.byBoundary[boundary] = root
	}
	return roots, nil
}

type observedName struct {
	root *os.Root
	name string
}

func (n observedName) stat() (os.FileInfo, error) {
	if n.root != nil {
		return n.root.Stat(n.name)
	}
	return os.Stat(n.name)
}

func (n observedName) lstat() (os.FileInfo, error) {
	if n.root != nil {
		return n.root.Lstat(n.name)
	}
	return os.Lstat(n.name)
}

func (n observedName) openFile(expected os.FileInfo, maxBytes int64) (*os.File, os.FileInfo, error) {
	if n.root != nil {
		return filesystem.OpenFileAtExpected(n.root, n.name, expected, maxBytes)
	}
	return filesystem.OpenFileExpected(n.name, expected, maxBytes)
}

func (n observedName) verifyFile(file *os.File, opened os.FileInfo) error {
	if n.root != nil {
		return filesystem.VerifyAtVersion(file, opened, n.root, n.name)
	}
	return filesystem.VerifyPathVersion(file, opened, n.name)
}

func (n observedName) openDirectory(expected os.FileInfo) (*os.File, os.FileInfo, error) {
	if n.root != nil {
		return filesystem.OpenDirectoryAtExpected(n.root, n.name, expected)
	}
	return filesystem.OpenDirectoryExpected(n.name, expected)
}

func (n observedName) child(entry string) observedName {
	return observedName{root: n.root, name: filepath.Join(n.name, entry)}
}

func (r *observationRoots) access(boundary, physical string) (observedName, bool, error) {
	if boundary == "" {
		return observedName{name: physical}, true, nil
	}
	root := r.byBoundary[boundary]
	if root != nil {
		named, err := os.Stat(boundary)
		if errors.Is(err, os.ErrNotExist) {
			return observedName{}, false, nil
		}
		if err != nil {
			return observedName{}, false, fmt.Errorf("inspect observation boundary %q: %w", boundary, err)
		}
		pinned, err := root.Stat(".")
		if err != nil {
			return observedName{}, false, fmt.Errorf("inspect pinned observation boundary %q: %w", boundary, err)
		}
		if !os.SameFile(named, pinned) {
			return observedName{}, false, fmt.Errorf("observation boundary %q was replaced", boundary)
		}
	}
	inside, err := filesystem.ContainsPath(boundary, physical)
	if err != nil || !inside {
		return observedName{}, false, err
	}
	name, err := filepath.Rel(boundary, physical)
	if err != nil {
		return observedName{}, false, err
	}
	if root == nil {
		root, err = os.OpenRoot(boundary)
		if errors.Is(err, os.ErrNotExist) {
			return observedName{}, false, nil
		}
		if err != nil {
			return observedName{}, false, fmt.Errorf("open observation boundary %q: %w", boundary, err)
		}
		r.byBoundary[boundary] = root
	}
	return observedName{root: root, name: name}, true, nil
}

func (r *observationRoots) Close() error {
	if r == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		boundaries := make([]string, 0, len(r.byBoundary))
		for boundary := range r.byBoundary {
			boundaries = append(boundaries, boundary)
		}
		slices.Sort(boundaries)
		for _, boundary := range boundaries {
			if r.byBoundary[boundary] == nil {
				continue
			}
			if err := r.byBoundary[boundary].Close(); err != nil {
				r.closeErr = errors.Join(r.closeErr, fmt.Errorf("close observation boundary %q: %w", boundary, err))
			}
		}
	})
	return r.closeErr
}
