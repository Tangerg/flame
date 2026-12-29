package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"
)

type Resolver struct{}

func (Resolver) CanonicalPath(path string) (string, error) {
	resolved, err := filesystem.CanonicalPath(path)
	if err != nil {
		return "", unavailableWorkspace(path, err)
	}
	return resolved, nil
}

func (Resolver) ResolveExistingDir(path string) (string, error) {
	resolved, err := filesystem.CanonicalDirectory(path)
	if err != nil {
		return "", unavailableWorkspace(path, err)
	}
	return resolved, nil
}

func unavailableWorkspace(path string, err error) error {
	return fmt.Errorf("%w: %q: %w", workspace.ErrCWDUnavailable, path, err)
}

func (Resolver) ResolveInRoot(root, path string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", filesystem.ErrAbsolutePathRequired
	}
	if path == "" {
		return "", workspace.ErrPathRequired
	}
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, path)
	}
	rel, inside := filesystem.RelativeTo(root, abs)
	if !inside {
		return "", workspace.ErrPathOutsideRoot
	}
	return rel, nil
}

func (r Resolver) RemovalAffectsDirectory(root, address string) (bool, error) {
	// The saved address can be lost even if it currently points outside the tree.
	if _, inside := filesystem.RelativeTo(root, address); inside {
		return true, nil
	}
	current, err := r.ResolveExistingDir(address)
	switch {
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR), errors.Is(err, filesystem.ErrNotDirectory):
		return false, nil
	case err != nil:
		return false, err
	}
	_, inside := filesystem.RelativeTo(root, current)
	return inside, nil
}

func (r Resolver) ResolveExistingInRoot(root, path string) (string, error) {
	rel, err := r.ResolveInRoot(root, path)
	if err != nil {
		return "", err
	}
	_, err = filesystem.ResolveInside(root, rel)
	if errors.Is(err, filesystem.ErrOutside) {
		return "", workspace.ErrPathOutsideRoot
	}
	return rel, err
}

func (r Resolver) Inspect(path string) (workspace.DirectoryInspection, error) {
	info, err := r.Resolve(path)
	return info.DirectoryInspection, err
}

func (r Resolver) Resolve(path string) (workspace.Info, error) {
	cwd, err := r.CanonicalPath(path)
	if err != nil {
		return workspace.Info{}, err
	}
	resolved := workspace.Info{Path: cwd, DirectoryInspection: workspace.DirectoryInspection{RepositoryRoot: cwd}}
	info, err := os.Stat(cwd)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			resolved.Missing = true
			return resolved, nil
		}
		return workspace.Info{}, unavailableWorkspace(path, err)
	}
	if !info.IsDir() {
		resolved.Missing = true
		return resolved, nil
	}

	resolved.ID, err = directoryid.Of(cwd)
	if err != nil {
		return workspace.Info{}, unavailableWorkspace(path, err)
	}
	marker, err := repository.Marker(cwd)
	if err != nil {
		return workspace.Info{}, err
	}
	if marker == "" {
		return resolved, nil
	}
	resolved.RepositoryRoot = filepath.Dir(marker)
	resolved.RepositoryID, err = directoryid.Of(resolved.RepositoryRoot)
	if err != nil {
		return workspace.Info{}, unavailableWorkspace(resolved.RepositoryRoot, err)
	}
	return resolved, nil
}

func (Resolver) Bind(path string) (session.Workspace, error) {
	bound, err := directoryid.Bind(path)
	if err != nil {
		return session.Workspace{}, unavailableWorkspace(path, err)
	}
	return bound, nil
}
