package workspace

import (
	"errors"
	"fmt"

	"github.com/samber/lo"
)

var (
	ErrCWDUnavailable       = errors.New("workspace: cwd is unavailable")
	ErrCWDReplaced          = fmt.Errorf("%w: another directory took its place", ErrCWDUnavailable)
	ErrPathRequired         = errors.New("workspace: path required")
	ErrPathOutsideRoot      = errors.New("workspace: path outside root")
	ErrInvalidFileRange     = errors.New("the file has no such lines")
	ErrFileReadTooLarge     = errors.New("the file is too large to read")
	ErrNotRegularFile       = errors.New("it is not a file")
	ErrUnsupportedFile      = errors.New("it is not a UTF-8 text file")
	ErrInvalidGrepQuery     = errors.New("the search text is not valid")
	ErrGrepResultTooLarge   = errors.New("the files are too large to search")
	ErrInvalidFileReadLimit = errors.New("workspace: invalid file read byte limit")
)

type DirectoryInspection struct {
	ID             string
	RepositoryID   string
	Replaced       bool
	RepositoryRoot string
	Missing        bool
}

type Info struct {
	Path string
	DirectoryInspection
}

type directoryInspector interface {
	Inspect(path string) (DirectoryInspection, error)
}

type paths interface {
	ResolveExistingDir(path string) (string, error)
	ResolveInRoot(root, path string) (string, error)
	ResolveExistingInRoot(root, path string) (string, error)
	RemovalAffectsDirectory(root, address string) (bool, error)
}

type Scope struct {
	defaultWorkspacePath string
	userHome             string
	paths                paths
}

func NewScope(defaultWorkspacePath, userHome string, paths paths) (*Scope, error) {
	if lo.IsNil(paths) {
		return nil, errors.New("workspace: path resolver is required")
	}
	return &Scope{defaultWorkspacePath: defaultWorkspacePath, userHome: userHome, paths: paths}, nil
}

func (s *Scope) ResolveRoot(cwd string) (string, error) {
	root := cwd
	if root == "" {
		root = s.defaultWorkspacePath
	}
	return s.paths.ResolveExistingDir(root)
}
