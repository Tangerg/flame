package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"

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
	position := workspaceapp.DirectoryPosition{
		Revision: fmt.Sprintf("%s:%d:%d:%d", id, info.ModTime().UnixNano(), info.Size(), info.Mode()),
	}
	if plan.After != nil {
		if plan.After.Revision != position.Revision {
			return workspaceapp.DirectoryPage{}, workspaceapp.ErrPageCursor
		}
		position.Offset = plan.After.Offset
	}
	scope.handle = handle
	if err := seekDirectory(ctx, directory, position.Offset); err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	result, err := scope.readPage(ctx, b.Git, directory, plan, position)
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
	minimumDirectoryRead = 64
	minimumDirectoryScan = 256
	directoryScanPerItem = 4
)

func (scope fileSelection) readPage(ctx context.Context, backend git.Workspace, directory *os.File, plan workspaceapp.DirectoryListPlan, position workspaceapp.DirectoryPosition) (workspaceapp.DirectoryPage, error) {
	var result workspaceapp.DirectoryPage
	budget := max(minimumDirectoryScan, plan.Limit*directoryScanPerItem)
	var unread bool
	for result.ScannedEntries < budget && len(result.Entries) < plan.Limit {
		if err := context.Cause(ctx); err != nil {
			return workspaceapp.DirectoryPage{}, err
		}
		readSize := max(minimumDirectoryRead, plan.Limit-len(result.Entries))
		children, readErr := directory.ReadDir(min(readSize, budget-result.ScannedEntries))
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return workspaceapp.DirectoryPage{}, fmt.Errorf("read directory page: %w", readErr)
		}
		before := result.ScannedEntries
		if err := scope.appendDirectoryEntries(ctx, backend, children, plan, &result); err != nil {
			return workspaceapp.DirectoryPage{}, err
		}
		if result.ScannedEntries-before < len(children) {
			unread = true
			break
		}
		if errors.Is(readErr, io.EOF) {
			return result, nil
		}
	}
	if err := context.Cause(ctx); err != nil {
		return workspaceapp.DirectoryPage{}, err
	}
	if !unread {
		_, err := directory.ReadDir(1)
		switch {
		case err == nil:
		case errors.Is(err, io.EOF):
			return result, nil
		default:
			return workspaceapp.DirectoryPage{}, fmt.Errorf("check directory continuation: %w", err)
		}
	}
	// The next page reopens at the first unprocessed directory entry.
	position.Offset += result.ScannedEntries
	result.Next = &position
	result.BudgetExhausted = result.ScannedEntries >= budget
	return result, nil
}

func seekDirectory(ctx context.Context, directory *os.File, offset int) error {
	for remaining := offset; remaining > 0; {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		entries, err := directory.ReadDir(min(remaining, minimumDirectoryScan))
		remaining -= len(entries)
		if errors.Is(err, io.EOF) {
			return workspaceapp.ErrPageCursor
		}
		if err != nil {
			return fmt.Errorf("seek directory page: %w", err)
		}
	}
	return nil
}

func (s fileSelection) appendDirectoryEntries(ctx context.Context, backend git.Workspace, children []os.DirEntry, plan workspaceapp.DirectoryListPlan, result *workspaceapp.DirectoryPage) error {
	directory := s.selectedPath()
	var ignored map[string]bool
	repository := false
	if !plan.IncludeIgnored && len(children) > 0 {
		names := make([]string, len(children))
		for index, child := range children {
			names[index] = child.Name()
		}
		var err error
		ignored, err = backend.IgnoredChildren(ctx, directory, names)
		switch {
		case err == nil:
			repository = true
		case errors.Is(err, git.ErrNotRepo), errors.Is(err, git.ErrUnavailable):
		default:
			return err
		}
	}
	for _, child := range children {
		if len(result.Entries) == plan.Limit {
			break
		}
		name := child.Name()
		result.ScannedEntries++
		var excluded bool
		switch {
		case name == git.MetadataDirectory:
			excluded = true
		case ignored[name] && child.IsDir():
			tracked, err := backend.HasTrackedFiles(ctx, directory, name)
			if err != nil {
				return err
			}
			excluded = !tracked
		default:
			excluded = ignored[name] || (!repository && !plan.IncludeIgnored && child.IsDir() && backstopExclude[name])
		}
		if excluded {
			result.ExcludedEntries++
			continue
		}
		entry, exists, err := s.inspect(path.Join(s.logical, name))
		if err != nil {
			return err
		}
		if !exists {
			result.ExcludedEntries++
			continue
		}
		result.Entries = append(result.Entries, entry)
	}
	return nil
}
