package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/fileobservation"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
)

type FileWatcher struct {
	lifetime context.Context
	git      git.Workspace
}

func NewFileWatcher(lifetime context.Context, backend git.Workspace) FileWatcher {
	return FileWatcher{lifetime: lifetime, git: backend}
}

func (w FileWatcher) Watch(scopes []workspaceapp.WatchScope, notify func(workspaceapp.ObservationChange), fail func(error)) (io.Closer, error) {
	if notify == nil || fail == nil {
		return nil, errors.New("workspace: observation callbacks are required")
	}
	targets := make([]fileobservation.Target, 0)
	changes := make(map[string]workspaceapp.ObservationChange)
	rootScopes := make(map[string][]workspaceapp.ObservationChange)
	roots := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if _, observed := rootScopes[scope.Root]; !observed {
			roots = append(roots, scope.Root)
		}
		rootScopes[scope.Root] = append(rootScopes[scope.Root], workspaceapp.ObservationChange{Key: scope.Key, Root: scope.Root})
		for _, path := range scope.Paths {
			key := strconv.Itoa(len(targets))
			targets = append(targets, fileobservation.Target{
				Key: key, Path: filepath.Join(scope.Root, path), Boundary: scope.Root,
				MaxBytes: workspaceapp.MaxWatchFileBytes, MaxEntries: workspaceapp.MaxWatchDirectoryEntries,
			})
			changes[key] = workspaceapp.ObservationChange{Key: scope.Key, Root: scope.Root, Paths: []string{path}}
		}
	}
	files, err := fileobservation.Watch(targets, func(keys []string) {
		batch := make(map[string]workspaceapp.ObservationChange)
		for _, key := range keys {
			change := changes[key]
			previous := batch[change.Key]
			change.Paths = append(previous.Paths, change.Paths...)
			batch[change.Key] = change
		}
		for _, scope := range scopes {
			if change, changed := batch[scope.Key]; changed {
				notify(change)
			}
		}
	}, func(err error) { fail(observationError(err)) })
	if err != nil {
		return nil, fmt.Errorf("observe workspace paths: %w", observationError(err))
	}
	git, err := w.git.WatchChanges(w.lifetime, roots, func(changed []string) {
		for _, root := range changed {
			for _, scope := range rootScopes[root] {
				notify(scope)
			}
		}
	}, fail)
	if err != nil {
		return nil, errors.Join(vcsError(err), files.Close())
	}
	return fileWatch{files: files, git: git}, nil
}

type fileWatch struct{ files, git io.Closer }

func (w fileWatch) Close() error { return errors.Join(w.files.Close(), w.git.Close()) }

func observationError(err error) error {
	if errors.Is(err, fileobservation.ErrBoundaryReplaced) {
		return fmt.Errorf("%w: %w", workspaceapp.ErrPathOutsideRoot, err)
	}
	return err
}
