package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

func (b FileBrowser) ListDirectory(ctx context.Context, root string, plan workspaceapp.DirectoryListPlan) (_ workspaceapp.DirectoryPage, err error) {
	scope, err := resolveFileSelection(root, plan.Path)
	if err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	if !scope.directory {
		return workspaceapp.DirectoryPage{}, fmt.Errorf("%w: %q is not a directory", workspaceapp.ErrInvalidFileListPath, plan.Path)
	}
	if insideGitMetadata(scope.physical) {
		if plan.After != nil {
			return workspaceapp.DirectoryPage{}, workspaceapp.ErrPageCursor
		}
		return workspaceapp.DirectoryPage{}, nil
	}
	handle, err := os.OpenRoot(scope.root)
	if err != nil {
		return workspaceapp.DirectoryPage{}, fmt.Errorf("open directory root: %w", err)
	}
	defer func() { err = errors.Join(err, handle.Close()) }()
	name := rootPath(scope.physical)
	directory, info, err := filesystem.OpenDirectoryAt(handle, name)
	if err != nil {
		return workspaceapp.DirectoryPage{}, fmt.Errorf("open directory page: %w", err)
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	id, err := filesystem.FileID(directory)
	if err != nil {
		return workspaceapp.DirectoryPage{}, fmt.Errorf("identify directory page: %w", err)
	}
	revision := fmt.Sprintf("%s:%d:%d:%d", id, info.ModTime().UnixNano(), info.Size(), info.Mode())
	if plan.After != nil && plan.After.Revision != revision {
		return workspaceapp.DirectoryPage{}, workspaceapp.ErrPageCursor
	}
	scope.handle = handle
	result, err := scope.readPage(ctx, b.Git, directory, plan, revision)
	if err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	if err := filesystem.VerifyAtVersion(directory, info, handle, name); err != nil {
		if errors.Is(err, filesystem.ErrChanged) {
			return workspaceapp.DirectoryPage{}, fmt.Errorf("%w: %w", workspaceapp.ErrPageCursor, err)
		}
		return workspaceapp.DirectoryPage{}, err
	}
	return result, nil
}

const (
	directoryReadBatch   = 64
	minimumDirectoryScan = 256
	directoryScanPerItem = 4
)

func (scope fileSelection) readPage(ctx context.Context, backend git.Workspace, directory *os.File, plan workspaceapp.DirectoryListPlan, revision string) (workspaceapp.DirectoryPage, error) {
	budget := max(minimumDirectoryScan, plan.Limit*directoryScanPerItem)
	children, err := orderedDirectoryWindow(ctx, directory, plan.After, budget+1)
	if err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	candidates := children[:min(budget, len(children))]
	var ignored map[string]bool
	if !plan.IncludeIgnored && len(candidates) > 0 {
		ignored, err = scope.ignoredChildren(ctx, backend, candidates)
		if err != nil {
			return workspaceapp.DirectoryPage{}, err
		}
	}
	var result workspaceapp.DirectoryPage
	for _, child := range candidates {
		if err := context.Cause(ctx); err != nil {
			return workspaceapp.DirectoryPage{}, err
		}
		if len(result.Entries) == plan.Limit {
			break
		}
		result.ScannedEntries++
		if child.name == git.MetadataDirectory || ignored[child.name] {
			result.ExcludedEntries++
			continue
		}
		entry, exists, err := scope.inspect(path.Join(scope.logical, child.name))
		if err != nil {
			return workspaceapp.DirectoryPage{}, err
		}
		if !exists {
			result.ExcludedEntries++
			continue
		}
		result.Entries = append(result.Entries, entry)
	}
	if err := context.Cause(ctx); err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	if result.ScannedEntries < len(children) {
		last := children[result.ScannedEntries-1]
		result.Next = &workspaceapp.DirectoryPosition{
			Name: last.name, Directory: last.directory, Revision: revision,
		}
		result.BudgetExhausted = result.ScannedEntries == budget
	}
	return result, nil
}

type directoryChild struct {
	name       string
	foldedName string
	directory  bool
}

func newDirectoryChild(name string, directory bool) directoryChild {
	return directoryChild{name: name, foldedName: strings.ToLower(name), directory: directory}
}

func compareDirectoryChildren(left, right directoryChild) int {
	if left.directory != right.directory {
		if left.directory {
			return -1
		}
		return 1
	}
	if order := cmp.Compare(left.foldedName, right.foldedName); order != 0 {
		return order
	}
	return cmp.Compare(left.name, right.name)
}

func orderedDirectoryWindow(ctx context.Context, directory *os.File, position *workspaceapp.DirectoryPosition, size int) ([]directoryChild, error) {
	var after directoryChild
	if position != nil {
		after = newDirectoryChild(position.Name, position.Directory)
	}
	// The filesystem has its own iteration order. Keep only the next ordered
	// window and a continuation sentinel, even in very large directories.
	var window []directoryChild
	for {
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		entries, err := directory.ReadDir(directoryReadBatch)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read directory page: %w", err)
		}
		for _, entry := range entries {
			child := newDirectoryChild(entry.Name(), entry.IsDir())
			if position == nil || compareDirectoryChildren(child, after) > 0 {
				window = append(window, child)
			}
		}
		if len(window) >= size*2 {
			slices.SortFunc(window, compareDirectoryChildren)
			clear(window[size:])
			window = window[:size]
		}
		if errors.Is(err, io.EOF) {
			slices.SortFunc(window, compareDirectoryChildren)
			return window[:min(size, len(window))], nil
		}
	}
}

func (s fileSelection) ignoredChildren(ctx context.Context, backend git.Workspace, children []directoryChild) (map[string]bool, error) {
	names := make([]string, len(children))
	for i, child := range children {
		names[i] = child.name
	}
	ignored, err := backend.IgnoredChildren(ctx, s.selectedPath(), names)
	if !errors.Is(err, git.ErrNotRepo) && !errors.Is(err, git.ErrUnavailable) {
		return ignored, err
	}
	ignored = make(map[string]bool)
	for _, child := range children {
		if child.directory && backstopExclude[child.name] {
			ignored[child.name] = true
		}
	}
	return ignored, nil
}
