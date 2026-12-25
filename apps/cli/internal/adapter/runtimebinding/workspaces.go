package runtimebinding

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	workspaceFilePageLimit           = 500
	maximumWorkspaceFilePageRequests = 40
)

func (r *Connection) Resolve(ctx context.Context, path string) (workspace.Workspace, error) {
	locator := protocol.Locator{Kind: protocol.LocatorDefault}
	if path != "" {
		locator = protocol.Locator{Kind: protocol.LocatorHostPath, Path: path}
	}
	resolved, err := r.client.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: locator})
	if path != "" && errors.Is(err, protocol.ErrWorkspaceUnavailable) {
		return workspace.Workspace{}, fmt.Errorf("workspace %s: %w", path, classifyError(err))
	}
	if err != nil {
		return workspace.Workspace{}, classifyError(err)
	}
	if resolved == nil {
		return workspace.Workspace{}, runtimeContractViolation("resolve workspace returned nil")
	}
	return resolvedWorkspace(*resolved), nil
}

func (r *Connection) List(ctx context.Context) ([]workspace.Summary, error) {
	var query protocol.ListWorkspacesRequest
	var values []protocol.Workspace
	for {
		result, err := r.client.ListWorkspaces(ctx, query)
		if err != nil {
			return nil, classifyError(err)
		}
		values = append(values, result.Data...)
		if result.NextCursor == "" {
			break
		}
		if result.NextCursor == query.Cursor {
			return nil, runtimeContractViolation("workspace catalog did not advance")
		}
		query.Cursor = result.NextCursor
	}
	summaries, err := projectUniqueValues(
		"list workspaces",
		values,
		projectWorkspaceSummary,
		func(summary workspace.Summary) string { return summary.Workspace.ID },
	)
	if err != nil {
		return nil, err
	}
	for _, summary := range summaries {
		if summary.LastActive == nil || summary.LastActive.IsZero() {
			return nil, runtimeContractViolation(
				"list workspaces returned workspace %q without an activity time", summary.Workspace.Path,
			)
		}
	}
	return summaries, nil
}

func (r *Connection) ListTaskWorktrees(ctx context.Context, path string) (workspace.TaskCatalog, error) {
	var out workspace.TaskCatalog
	if err := r.requireFeature(protocol.FeatureGit); err != nil {
		return out, err
	}
	source, err := r.Resolve(ctx, path)
	if err != nil {
		return out, err
	}
	current, err := r.client.ListTasks(ctx, protocol.ListTasksRequest{WorkspaceID: source.ID})
	if err != nil {
		return out, classifyError(err)
	}
	if len(current.Data) > 0 {
		source, err = r.sessionWorkspace(ctx, current.Data[0].SourceID)
		if err != nil {
			return out, err
		}
	}
	checkout, err := r.client.GetWorkspaceCheckout(ctx, protocol.WorkspaceRequest{WorkspaceID: source.ID})
	if err != nil {
		return out, classifyError(err)
	}
	if checkout == nil {
		return out, nil
	}
	out.Source, out.Revision = source, checkout.Revision
	query := protocol.ListTasksRequest{SourceID: source.ID}
	var pages pagination.Traversal
	for {
		page, err := r.client.ListTasks(ctx, query)
		if err != nil {
			return workspace.TaskCatalog{}, classifyError(err)
		}
		for _, task := range page.Data {
			if !task.Available {
				continue
			}
			located, err := r.taskDirectory(ctx, task)
			if err != nil {
				return workspace.TaskCatalog{}, err
			}
			if located.Workspace.IsAvailable() {
				out.Tasks = append(out.Tasks, located)
			}
		}
		if page.NextCursor == "" {
			return out, nil
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return workspace.TaskCatalog{}, err
		}
		query.Cursor = page.NextCursor
	}
}

func (r *Connection) taskDirectory(ctx context.Context, task protocol.TaskTree) (workspace.TaskDirectory, error) {
	location, err := r.sessionWorkspace(ctx, task.WorkspaceID)
	if err != nil {
		return workspace.TaskDirectory{}, err
	}
	return workspace.TaskDirectory{ID: task.ID, BaseCommit: task.BaseCommit, Workspace: location}, nil
}

func (r *Connection) CreateTaskWorktree(ctx context.Context, commandID authoring.CommandID, request protocol.CreateTaskRequest, mode mutation.Delivery) (workspace.TaskDirectory, error) {
	options, err := r.originalCommandOptions(commandID)
	if err != nil {
		return workspace.TaskDirectory{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	task, err := r.deliver(ctx, mode, "tasks.create", options, func() (*protocol.TaskTree, error) {
		if err := r.requireFeature(protocol.FeatureGit); err != nil {
			return nil, err
		}
		return r.client.CreateTask(ctx, request, options)
	})
	if err != nil {
		return workspace.TaskDirectory{}, err
	}
	if task == nil || task.SourceID != request.SourceID || task.WorkspaceID == "" {
		return workspace.TaskDirectory{}, fmt.Errorf("%w: %w", authoring.ErrCommandOutcomeUnknown, runtimeContractViolation("create task returned an invalid checkout"))
	}
	result, err := r.taskDirectory(ctx, *task)
	if err != nil {
		return workspace.TaskDirectory{}, fmt.Errorf("%w: locate created worktree: %w", authoring.ErrCommandOutcomeUnknown, err)
	}
	return result, nil
}

func (r *Connection) gitWorkspace(ctx context.Context, path string) (string, error) {
	if err := r.requireFeature(protocol.FeatureGit); err != nil {
		return "", err
	}
	root, err := r.Resolve(ctx, path)
	return root.ID, err
}

func (r *Connection) changes(ctx context.Context, workspaceID string, mode protocol.ComparisonMode) (*protocol.Changes, error) {
	request := protocol.ListChangesRequest{WorkspaceID: workspaceID, Mode: mode}
	var values protocol.Changes
	var pages pagination.Traversal
	for {
		page, err := r.client.ListChanges(ctx, request)
		if err != nil {
			return nil, classifyError(err)
		}
		if page == nil || page.Comparison.WorkspaceID != workspaceID || page.Comparison.Mode != mode || request.Cursor != "" && values.Comparison != page.Comparison {
			return nil, runtimeContractViolation("change comparison shifted while paging")
		}
		values.Comparison = page.Comparison
		values.Data = append(values.Data, page.Data...)
		if page.NextCursor == "" {
			return &values, nil
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, err
		}
		request.Revision, request.Cursor = values.Comparison.Revision, page.NextCursor
	}
}
func (r *Connection) Changes(ctx context.Context, path string) ([]workspace.Change, error) {
	workspaceID, err := r.gitWorkspace(ctx, path)
	if err != nil {
		return nil, err
	}
	list, err := r.changes(ctx, workspaceID, protocol.CompareAll)
	if err != nil {
		return nil, err
	}
	return projectUniqueValues("list workspace changes", list.Data, projectChange, func(change workspace.Change) string { return change.Path })
}

func (r *Connection) Diff(ctx context.Context, request workspace.DiffRequest) (workspace.Diff, error) {
	if err := request.Validate(); err != nil {
		return workspace.Diff{}, err
	}
	workspaceID, err := r.gitWorkspace(ctx, request.Workspace)
	if err != nil {
		return workspace.Diff{}, err
	}
	query := protocol.GetDiffRequest{WorkspaceID: workspaceID, Mode: cmp.Or(request.Mode, protocol.CompareAll), Format: cmp.Or(request.Format, protocol.DiffFormatRows)}
	path, err := workspacePath(request.Workspace, request.Path)
	if err != nil {
		return workspace.Diff{}, err
	}
	if path != "" {
		list, err := r.changes(ctx, workspaceID, query.Mode)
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
	value, err := r.client.GetDiff(ctx, query)
	if err != nil {
		return workspace.Diff{}, classifyError(err)
	}
	if value == nil || value.Format != query.Format || value.Comparison.WorkspaceID != workspaceID || value.Comparison.Mode != query.Mode ||
		query.Revision != "" && value.Comparison.Revision != query.Revision || (value.Files == nil) == (value.Manifest == nil) {
		return workspace.Diff{}, runtimeContractViolation("diff does not match its comparison")
	}
	files := value.Files
	if value.Manifest != nil {
		raw, err := r.readContent(ctx, value.Manifest)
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

func (r *Connection) Search(ctx context.Context, request workspace.SearchRequest) (protocol.Search, error) {
	if err := request.Validate(); err != nil {
		return protocol.Search{}, err
	}
	root, path, err := r.locate(ctx, request.Workspace, request.Path)
	if err != nil {
		return protocol.Search{}, err
	}
	value, err := r.client.SearchFiles(ctx, protocol.SearchFilesRequest{
		WorkspaceID: root.ID, Query: request.Query, In: protocol.SearchContent, Directory: path,
		PageQuery: protocol.PageQuery{Limit: new(pagination.MaximumPageSize)},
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

func (r *Connection) locate(ctx context.Context, root, name string) (workspace.Workspace, string, error) {
	target, err := r.Resolve(ctx, root)
	if err != nil {
		return workspace.Workspace{}, "", err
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

func (r *Connection) FileNames(ctx context.Context, root, folder string) (workspace.FileNames, error) {
	target, directory, err := r.locate(ctx, root, folder)
	if err != nil {
		return workspace.FileNames{}, err
	}
	named, err := r.client.ListFilePaths(ctx, protocol.ListFilePathsRequest{WorkspaceID: target.ID, Directory: directory})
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

func (r *Connection) Files(ctx context.Context, request workspace.FilesRequest) (workspace.FileListing, error) {
	if err := request.Validate(); err != nil {
		return workspace.FileListing{}, err
	}
	root, path, err := r.locate(ctx, request.Workspace, request.Path)
	if err != nil {
		return workspace.FileListing{}, err
	}
	result := workspace.FileListing{Directory: path}
	var pages pagination.Traversal
	for {
		if err := context.Cause(ctx); err != nil {
			return workspace.FileListing{}, err
		}
		page, err := r.client.ListFiles(ctx, protocol.ListFilesRequest{
			WorkspaceID: root.ID, Directory: path, Glob: request.Glob,
			Recursive: request.Recursive, IncludeIgnored: request.IncludeIgnored,
			PageQuery: protocol.PageQuery{Limit: new(workspaceFilePageLimit), Cursor: pages.Cursor()},
		})
		if err != nil {
			return workspace.FileListing{}, classifyError(err)
		}
		if err := validateFilePage(page, pages.Cursor(), workspaceFilePageLimit); err != nil {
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

func (r *Connection) Read(ctx context.Context, request workspace.ReadRequest) (workspace.FileContent, error) {
	if err := request.Validate(); err != nil {
		return workspace.FileContent{}, err
	}
	root, path, err := r.locate(ctx, request.Workspace, request.Path)
	if err != nil {
		return workspace.FileContent{}, err
	}
	value, err := r.client.ReadFile(ctx, protocol.ReadFileRequest{
		WorkspaceID: root.ID, Path: path, Mode: protocol.ReadText,
		FirstLine: protocolOptionalPositiveInt(request.FirstLine),
	})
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

func (r *Connection) sessionWorkspace(ctx context.Context, id string) (workspace.Workspace, error) {
	if id == "" {
		return workspace.Workspace{}, nil
	}
	page, err := r.client.ListWorkspaces(ctx, protocol.ListWorkspacesRequest{WorkspaceID: id})
	if err != nil {
		return workspace.Workspace{}, classifyError(err)
	}
	if page == nil || len(page.Data) != 1 || page.Data[0].ID != id {
		return workspace.Workspace{}, runtimeContractViolation("workspace lookup did not return %q", id)
	}
	return resolvedWorkspace(page.Data[0]), nil
}

func resolvedWorkspace(value protocol.Workspace) workspace.Workspace {
	return workspace.Workspace{ID: value.ID, Path: value.Root.HostPath, State: value.State}
}

func projectWorkspaceSummary(value protocol.Workspace) workspace.Summary {
	return workspace.Summary{
		Workspace:  resolvedWorkspace(value),
		Name:       value.Name,
		Sessions:   value.SessionCount,
		LastActive: value.LastActiveAt,
	}
}

func projectChange(value protocol.FileChange) workspace.Change {
	return workspace.Change{Path: value.Path, Status: value.Kind, PreviousPath: value.OldPath, Added: value.AddedLines, Removed: value.DeletedLines, Binary: value.Binary}
}
