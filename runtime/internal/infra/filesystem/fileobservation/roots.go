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

var ErrBoundaryReplaced = errors.New("observation boundary was replaced")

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

func changedDuringObservation(err error) bool {
	return errors.Is(err, filesystem.ErrChanged) || errors.Is(err, os.ErrNotExist)
}

// listDirectory finds no entries when the directory that was inspected is gone.
func listDirectory(directory filesystem.Location, inspected os.FileInfo, limit int) ([]os.DirEntry, bool, error) {
	entries, more, err := directory.Expect(inspected).List(limit)
	if changedDuringObservation(err) {
		return nil, false, nil
	}
	return entries, more, err
}

func (r *observationRoots) access(boundary, physical string) (filesystem.Location, bool, error) {
	if boundary == "" {
		return filesystem.At(physical), true, nil
	}
	root := r.byBoundary[boundary]
	if root != nil {
		named, err := os.Stat(boundary)
		if errors.Is(err, os.ErrNotExist) {
			return filesystem.Location{}, false, nil
		}
		if err != nil {
			return filesystem.Location{}, false, fmt.Errorf("inspect observation boundary %q: %w", boundary, err)
		}
		pinned, err := root.Stat(".")
		if err != nil {
			return filesystem.Location{}, false, fmt.Errorf("inspect pinned observation boundary %q: %w", boundary, err)
		}
		if !os.SameFile(named, pinned) {
			return filesystem.Location{}, false, fmt.Errorf("%w: %q", ErrBoundaryReplaced, boundary)
		}
	}
	inside, err := filesystem.ContainsPath(boundary, physical)
	if err != nil || !inside {
		return filesystem.Location{}, false, err
	}
	name, err := filepath.Rel(boundary, physical)
	if err != nil {
		return filesystem.Location{}, false, err
	}
	if root == nil {
		root, err = os.OpenRoot(boundary)
		if errors.Is(err, os.ErrNotExist) {
			return filesystem.Location{}, false, nil
		}
		if err != nil {
			return filesystem.Location{}, false, fmt.Errorf("open observation boundary %q: %w", boundary, err)
		}
		r.byBoundary[boundary] = root
	}
	return filesystem.In(root, name), true, nil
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
