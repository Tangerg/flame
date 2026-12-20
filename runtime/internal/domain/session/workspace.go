package session

import (
	"fmt"
	pathpkg "path"
)

// A path locates a workspace. Only the captured directory identity can bind it.
type Workspace struct {
	id   string
	path string
}

func NewWorkspace(id, path string) (Workspace, error) {
	if id == "" {
		return Workspace{}, fmt.Errorf("%w: workspace identity is required", ErrInvalid)
	}
	if err := ValidateWorkspacePath(path); err != nil {
		return Workspace{}, err
	}
	return Workspace{id: id, path: path}, nil
}

func ValidateWorkspacePath(path string) error {
	if !pathpkg.IsAbs(path) || pathpkg.Clean(path) != path {
		return fmt.Errorf("%w: workspace path %q must be absolute and canonical", ErrInvalid, path)
	}
	return nil
}

func (w Workspace) Empty() bool  { return w.id == "" }
func (w Workspace) ID() string   { return w.id }
func (w Workspace) Path() string { return w.path }

func (w Workspace) Validate() error {
	if w.id == "" {
		return fmt.Errorf("%w: workspace is required", ErrInvalid)
	}
	return nil
}
