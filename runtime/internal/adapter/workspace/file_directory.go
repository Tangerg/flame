package workspace

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"
)

func (b FileBrowser) ListDirectory(ctx context.Context, root session.Workspace, plan workspaceapp.DirectoryListPlan) (_ workspaceapp.DirectoryPage, err error) {
	scope, err := resolveFileSelection(root, plan.Path)
	if err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	if !scope.directory {
		return workspaceapp.DirectoryPage{}, workspaceapp.ErrNotDirectory
	}
	if insideGitMetadata(scope.physical) {
		return workspaceapp.DirectoryPage{}, workspaceapp.ErrPathOutsideRoot
	}
	handle, err := openBoundRoot(scope.root)
	if err != nil {
		return workspaceapp.DirectoryPage{}, fmt.Errorf("open directory root: %w", err)
	}
	scope.directories = &directoryTrail{root: handle}
	defer func() { err = errors.Join(err, scope.directories.Close()) }()
	name := rootPath(scope.physical)
	directory, err := filesystem.In(handle, name).OpenDirectory()
	if err != nil {
		return workspaceapp.DirectoryPage{}, fmt.Errorf("open directory page: %w", err)
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	result, err := scope.readPage(ctx, b.repository(ctx), directory, plan, fileVersion(name, directory.Info()))
	if err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	if err := directory.Verify(); err != nil {
		if errors.Is(err, filesystem.ErrChanged) {
			return workspaceapp.DirectoryPage{}, fmt.Errorf("%w: %w", workspaceapp.ErrWorkspaceChanged, err)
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

func (scope fileSelection) readPage(ctx context.Context, backend git.Workspace, directory *filesystem.File, plan workspaceapp.DirectoryListPlan, stamp string) (workspaceapp.DirectoryPage, error) {
	budget := max(minimumDirectoryScan, plan.Limit*directoryScanPerItem)
	digest := sha256.New()
	digest.Write([]byte(stamp))
	children, err := scope.orderedDirectoryWindow(ctx, directory, plan.After, budget+1, digest)
	if err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	revision := fmt.Sprintf("%x", digest.Sum(nil))
	if plan.Revision != "" && plan.Revision != revision || plan.After != nil && plan.After.Revision != revision {
		return workspaceapp.DirectoryPage{}, workspaceapp.ErrWorkspaceChanged
	}
	candidates := children[:min(budget, len(children))]
	var ignored map[string]bool
	if len(candidates) > 0 {
		ignored, err = scope.ignoredChildren(ctx, backend, candidates)
		if err != nil {
			return workspaceapp.DirectoryPage{}, err
		}
	}
	glob, err := compileGlob(plan.Glob)
	if err != nil {
		return workspaceapp.DirectoryPage{}, fmt.Errorf("%w: %w", workspaceapp.ErrInvalidFileGlob, err)
	}
	result := workspaceapp.DirectoryPage{Revision: revision}
	for _, child := range candidates {
		if err := context.Cause(ctx); err != nil {
			return workspaceapp.DirectoryPage{}, err
		}
		if len(result.Entries) == plan.Limit {
			break
		}
		result.ScannedEntries++
		if child.name == repository.MetadataDirectory || !plan.IncludeIgnored && ignored[child.name] || len(glob) > 0 && !glob.matches(child.name) || !plan.NameQuery.Matches(child.name) {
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
		entry.Ignored = ignored[child.name]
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

func (scope fileSelection) orderedDirectoryWindow(ctx context.Context, directory *filesystem.File, position *workspaceapp.DirectoryPosition, size int, digest io.Writer) ([]directoryChild, error) {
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
			if entry.Name() != repository.MetadataDirectory {
				// A child can be rewritten without updating its parent directory timestamp.
				name := path.Join(scope.logical, entry.Name())
				found, exists, err := scope.find(name)
				if err != nil {
					return nil, err
				}
				if !exists {
					return nil, workspaceapp.ErrWorkspaceChanged
				}
				if _, err := io.WriteString(digest, fileVersion(name, found.info)); err != nil {
					return nil, err
				}
			}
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
