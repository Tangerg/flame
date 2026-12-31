package runtimebinding

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const maximumWorkspaceFilePageRequests = 40

func (c *Connection) Resolve(ctx context.Context, path string) (workspace.Binding, error) {
	locator := protocol.Locator{Kind: protocol.LocatorDefault}
	if path != "" {
		locator = protocol.Locator{Kind: protocol.LocatorHostPath, Path: path}
	}
	resolved, err := c.client.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: locator})
	if path != "" && errors.Is(err, protocol.ErrWorkspaceUnavailable) {
		return workspace.Binding{}, fmt.Errorf("workspace %s: %w", path, classifyError(err))
	}
	if err != nil {
		return workspace.Binding{}, classifyError(err)
	}
	if resolved == nil {
		return workspace.Binding{}, runtimeContractViolation("resolve workspace returned nil")
	}
	return workspace.BindingOf(*resolved), nil
}

func (c *Connection) ListWorkspaces(ctx context.Context) ([]protocol.Workspace, error) {
	return catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Workspace], error) {
		return c.client.ListWorkspaces(ctx, protocol.ListWorkspacesRequest{PageQuery: q})
	}, func(w protocol.Workspace) string { return w.ID })
}

func (c *Connection) ListTaskWorktrees(ctx context.Context, path string) (workspace.TaskCatalog, error) {
	var out workspace.TaskCatalog
	if err := c.requireFeature(protocol.FeatureGit); err != nil {
		return out, err
	}
	source, err := c.Resolve(ctx, path)
	if err != nil {
		return out, err
	}
	current, err := c.client.ListTasks(ctx, protocol.ListTasksRequest{WorkspaceID: source.ID})
	if err != nil {
		return out, classifyError(err)
	}
	if len(current.Data) > 0 {
		id := current.Data[0].SourceID
		index := slices.IndexFunc(current.Sources, func(w protocol.Workspace) bool { return w.ID == id })
		if index < 0 {
			return out, runtimeContractViolation("task catalog omitted source workspace %q", id)
		}
		source = workspace.BindingOf(current.Sources[index])
	}
	checkout, err := c.client.GetWorkspaceCheckout(ctx, protocol.WorkspaceRequest{WorkspaceID: source.ID})
	if err != nil {
		return out, classifyError(err)
	}
	if checkout == nil {
		return out, nil
	}
	out.Source, out.Revision = source, checkout.Revision
	tasks, err := catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.TaskTree], error) {
		page, err := c.client.ListTasks(ctx, protocol.ListTasksRequest{SourceID: source.ID, PageQuery: q})
		if err != nil {
			return nil, err
		}
		return &page.Page, nil
	}, func(task protocol.TaskTree) string { return task.ID })
	if err != nil {
		return workspace.TaskCatalog{}, err
	}
	for _, task := range tasks {
		if !task.Available {
			continue
		}
		located, err := c.taskDirectory(ctx, task)
		if err != nil {
			return workspace.TaskCatalog{}, err
		}
		if located.Workspace.IsAvailable() {
			out.Tasks = append(out.Tasks, located)
		}
	}
	return out, nil
}

func (c *Connection) taskDirectory(ctx context.Context, task protocol.TaskTree) (workspace.TaskDirectory, error) {
	location, err := c.sessionWorkspace(ctx, task.WorkspaceID)
	if err != nil {
		return workspace.TaskDirectory{}, err
	}
	return workspace.TaskDirectory{ID: task.ID, BaseCommit: task.BaseCommit, Workspace: location}, nil
}

func (c *Connection) CreateTaskWorktree(ctx context.Context, request protocol.CreateTaskRequest) (workspace.TaskDirectory, error) {
	const method = "tasks.create"
	if err := c.requireFeature(protocol.FeatureGit); err != nil {
		return workspace.TaskDirectory{}, err
	}
	action := request
	action.Revision = ""
	task, err := c.carryOut(ctx, journal.Write{Method: method, Action: action}, c.command(method, request, c.client.CreateTask))
	if err != nil {
		return workspace.TaskDirectory{}, err
	}
	if task.SourceID != request.SourceID || task.WorkspaceID == "" {
		return workspace.TaskDirectory{}, runtimeContractViolation("create task returned an invalid checkout")
	}
	created, err := c.taskDirectory(ctx, *task)
	if err != nil {
		return workspace.TaskDirectory{}, fmt.Errorf("the worktree is created, but could not be found: %w", err)
	}
	return created, nil
}

func (c *Connection) gitWorkspace(ctx context.Context, path string) (string, error) {
	if err := c.requireFeature(protocol.FeatureGit); err != nil {
		return "", err
	}
	root, err := c.Resolve(ctx, path)
	return root.ID, err
}

func (c *Connection) changes(ctx context.Context, workspaceID string, mode protocol.ComparisonMode) (*protocol.Changes, error) {
	var result protocol.Changes
	files, err := catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.FileChange], error) {
		page, err := c.client.ListChanges(ctx, protocol.ListChangesRequest{
			WorkspaceID: workspaceID, Mode: mode, Revision: result.Comparison.Revision, PageQuery: q,
		})
		if err != nil {
			return nil, err
		}
		if page.Comparison.WorkspaceID != workspaceID || page.Comparison.Mode != mode || q.Cursor != "" && result.Comparison != page.Comparison {
			return nil, runtimeContractViolation("change comparison shifted while paging")
		}
		result.Comparison = page.Comparison
		return &page.Page, nil
	}, func(file protocol.FileChange) string { return file.Path })
	if err != nil {
		return nil, err
	}
	result.Data = files
	return &result, nil
}

func (c *Connection) Changes(ctx context.Context, path string) ([]workspace.Change, error) {
	workspaceID, err := c.gitWorkspace(ctx, path)
	if err != nil {
		return nil, err
	}
	list, err := c.changes(ctx, workspaceID, protocol.CompareAll)
	if err != nil {
		return nil, err
	}
	changes := make([]workspace.Change, len(list.Data))
	for i, file := range list.Data {
		changes[i] = projectChange(file)
	}
	return changes, nil
}

func (c *Connection) Diff(ctx context.Context, request workspace.DiffRequest) (workspace.Diff, error) {
	if err := request.Validate(); err != nil {
		return workspace.Diff{}, err
	}
	workspaceID, err := c.gitWorkspace(ctx, request.Workspace)
	if err != nil {
		return workspace.Diff{}, err
	}
	query := protocol.GetDiffRequest{WorkspaceID: workspaceID, Mode: cmp.Or(request.Mode, protocol.CompareAll), Format: cmp.Or(request.Format, protocol.DiffFormatRows)}
	path, err := workspacePath(request.Workspace, request.Path)
	if err != nil {
		return workspace.Diff{}, err
	}
	if path != "" {
		list, err := c.changes(ctx, workspaceID, query.Mode)
		if err != nil {
			return workspace.Diff{}, err
		}
		query.Revision, query.ChangeIDs = list.Comparison.Revision, []string{}
		for _, file := range list.Data {
			if file.Path == path || file.OldPath == path || strings.HasPrefix(file.Path, path+"/") {
				query.ChangeIDs = append(query.ChangeIDs, file.ID)
			}
		}
	}
	value, err := c.client.GetDiff(ctx, query)
	if err != nil {
		return workspace.Diff{}, classifyError(err)
	}
	if value == nil || value.Format != query.Format || value.Comparison.WorkspaceID != workspaceID || value.Comparison.Mode != query.Mode ||
		query.Revision != "" && value.Comparison.Revision != query.Revision || (value.Files == nil) == (value.Manifest == nil) {
		return workspace.Diff{}, runtimeContractViolation("diff does not match its comparison")
	}
	files := value.Files
	if value.Manifest != nil {
		raw, err := c.readContent(ctx, value.Manifest)
		if err != nil {
			return workspace.Diff{}, err
		}
		if err := json.Unmarshal(raw, &files, json.RejectUnknownMembers(true)); err != nil {
			return workspace.Diff{}, err
		}
	}
	result := workspace.Diff{Comparison: value.Comparison}
	var text strings.Builder
	remaining := request.RowLimit.Rows()
	for _, file := range files {
		if value.Format == protocol.DiffFormatUnified {
			text.WriteString(file.Text)
			if file.Reason != "" {
				fmt.Fprintf(&text, "%q: %s\n", file.Change.Path, file.Reason)
			}
			continue
		}
		if request.RowLimit.Rows() > 0 && len(file.Rows) > remaining {
			result.Truncated = true
			break
		}
		remaining -= len(file.Rows)
		result.Files = append(result.Files, workspace.FileDiff{Change: projectChange(file.Change), Rows: file.Rows, Reason: file.Reason})
	}
	result.Patch = text.String()
	return result, result.Validate()
}

func (c *Connection) Search(ctx context.Context, request workspace.SearchRequest) (protocol.Search, error) {
	if err := request.Validate(); err != nil {
		return protocol.Search{}, err
	}
	root, path, err := c.locate(ctx, request.Workspace, request.Path)
	if err != nil {
		return protocol.Search{}, err
	}
	value, err := c.client.SearchFiles(ctx, protocol.SearchFilesRequest{
		WorkspaceID: root.ID, Query: request.Query, In: protocol.SearchContent, Directory: path,
		PageQuery: protocol.PageQuery{Limit: &c.discovery.Limits.PageSize},
	})
	if err != nil {
		return protocol.Search{}, classifyError(err)
	}
	if value == nil {
		return protocol.Search{}, runtimeContractViolation("search workspace files returned nil")
	}
	for _, entry := range value.Data {
		if entry.Span == nil {
			return protocol.Search{}, runtimeContractViolation("content match is missing its span")
		}
	}
	return *value, nil
}

func (c *Connection) locate(ctx context.Context, root, name string) (workspace.Binding, string, error) {
	target, err := c.Resolve(ctx, root)
	if err != nil {
		return workspace.Binding{}, "", err
	}
	path, err := workspacePath(target.Path, name)
	return target, path, err
}

// workspacePath turns a path as people type it into the form that Runtime takes:
// relative to the workspace, and empty for the workspace itself.
func workspacePath(root, name string) (string, error) {
	path := filepath.Clean(name)
	if filepath.IsAbs(path) {
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return "", classifyError(protocol.ErrPathForbidden)
		}
		path = relative
	}
	switch {
	case path == ".":
		return "", nil
	case !filepath.IsLocal(path):
		return "", classifyError(protocol.ErrPathForbidden)
	}
	return filepath.ToSlash(path), nil
}

func validateFilePage(page *protocol.Files, cursor string, limit int) error {
	if page == nil {
		return runtimeContractViolation("list workspace files after cursor %q returned a nil page", cursor)
	}

	if page.Scanned < len(page.Data) || page.Excluded < 0 || page.Excluded > page.Scanned || (page.NextCursor == "" && page.BudgetExhausted) {
		return runtimeContractViolation("list workspace files returned inconsistent coverage")
	}
	if len(page.Data) > limit {
		return runtimeContractViolation("list workspace files returned %d rows for limit %d", len(page.Data), limit)
	}
	return nil
}

func (c *Connection) FileNames(ctx context.Context, root, folder string) (workspace.FileNames, error) {
	target, directory, err := c.locate(ctx, root, folder)
	if err != nil {
		return workspace.FileNames{}, err
	}
	named, err := c.client.ListFilePaths(ctx, protocol.ListFilePathsRequest{WorkspaceID: target.ID, Directory: directory})
	if err != nil {
		return workspace.FileNames{}, classifyError(err)
	}
	if named == nil {
		return workspace.FileNames{}, runtimeContractViolation("list file paths returned nil")
	}
	if directory != "" {
		for i, path := range named.Paths {
			below, inside := strings.CutPrefix(path, directory+"/")
			if !inside {
				return workspace.FileNames{}, runtimeContractViolation("list file paths returned a path outside %q", directory)
			}
			named.Paths[i] = below
		}
	}
	return workspace.FileNames{Paths: named.Paths, More: named.Truncated}, nil
}

func (c *Connection) Files(ctx context.Context, request workspace.FilesRequest) (workspace.FileListing, error) {
	if err := request.Validate(); err != nil {
		return workspace.FileListing{}, err
	}
	root, path, err := c.locate(ctx, request.Workspace, request.Path)
	if err != nil {
		return workspace.FileListing{}, err
	}
	result := workspace.FileListing{Directory: path}
	var pages pagination.Traversal
	for {
		if err := context.Cause(ctx); err != nil {
			return workspace.FileListing{}, err
		}
		page, err := c.client.ListFiles(ctx, protocol.ListFilesRequest{
			WorkspaceID: root.ID, Directory: path, Glob: request.Glob,
			Recursive: request.Recursive, IncludeIgnored: request.IncludeIgnored,
			PageQuery: protocol.PageQuery{Limit: &c.discovery.Limits.PageSize, Cursor: pages.Cursor()},
		})
		if err != nil {
			return workspace.FileListing{}, classifyError(err)
		}
		if err := validateFilePage(page, pages.Cursor(), c.discovery.Limits.PageSize); err != nil {
			return workspace.FileListing{}, err
		}
		result.Entries = append(result.Entries, page.Data...)
		if err := pages.Advance(page.NextCursor); err != nil {
			return workspace.FileListing{}, runtimeContractViolation("list workspace files: %v", err)
		}
		result.More = pages.Cursor() != ""
		if !result.More || pages.Pages() >= maximumWorkspaceFilePageRequests {
			break
		}
	}
	if err := result.Validate(); err != nil {
		return workspace.FileListing{}, runtimeContractViolation("list workspace files returned an invalid projection: %v", err)
	}
	return result, nil
}

func (c *Connection) Read(ctx context.Context, request workspace.ReadRequest) (workspace.FileContent, error) {
	if err := request.Validate(); err != nil {
		return workspace.FileContent{}, err
	}
	root, path, err := c.locate(ctx, request.Workspace, request.Path)
	if err != nil {
		return workspace.FileContent{}, err
	}
	query := protocol.ReadFileRequest{WorkspaceID: root.ID, Path: path, Version: request.Version, Mode: protocol.ReadText}
	if request.FirstLine != 0 {
		query.FirstLine = &request.FirstLine
	}
	value, err := c.client.ReadFile(ctx, query)
	if err != nil {
		return workspace.FileContent{}, classifyError(err)
	}
	if value == nil || value.Text == nil {
		return workspace.FileContent{}, runtimeContractViolation("text read returned no text")
	}
	result := workspace.FileContent{
		Path: value.Path, Text: strings.TrimSuffix(strings.TrimSuffix(*value.Text, "\n"), "\r"),
		FirstLine: value.FirstLine, More: value.Range.End != value.Bytes,
	}
	if err := result.Validate(); err != nil {
		return workspace.FileContent{}, runtimeContractViolation("read workspace file returned an unreadable window: %v", err)
	}
	return result, nil
}

func (c *Connection) sessionWorkspace(ctx context.Context, id string) (workspace.Binding, error) {
	if id == "" {
		return workspace.Binding{}, nil
	}
	page, err := c.client.ListWorkspaces(ctx, protocol.ListWorkspacesRequest{WorkspaceID: id})
	if err != nil {
		return workspace.Binding{}, classifyError(err)
	}
	if page == nil || len(page.Data) != 1 || page.Data[0].ID != id {
		return workspace.Binding{}, runtimeContractViolation("workspace lookup did not return %q", id)
	}
	return workspace.BindingOf(page.Data[0]), nil
}

func projectChange(value protocol.FileChange) workspace.Change {
	return workspace.Change{Path: value.Path, Status: value.Kind, PreviousPath: value.OldPath, Added: value.AddedLines, Removed: value.DeletedLines, Binary: value.Binary}
}
