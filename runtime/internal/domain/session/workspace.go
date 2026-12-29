package session

import (
	"fmt"
	"path"
)

// A path locates a workspace. Only the captured directory identity can bind it.
type Workspace struct {
	id   string
	path string
}

func NewWorkspace(id, directory string) (Workspace, error) {
	if id == "" {
		return Workspace{}, fmt.Errorf("%w: workspace identity is required", ErrInvalid)
	}
	if err := ValidateWorkspacePath(directory); err != nil {
		return Workspace{}, err
	}
	return Workspace{id: id, path: directory}, nil
}

func ValidateWorkspacePath(directory string) error {
	if !path.IsAbs(directory) || path.Clean(directory) != directory {
		return fmt.Errorf("%w: workspace path %q must be absolute and canonical", ErrInvalid, directory)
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
