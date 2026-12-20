package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	WorkspacesResolve    Name = "workspaces.resolve"
	workspacesList       Name = "workspaces.list"
	WorkspaceCheckoutGet Name = "workspaces.checkout"
	WorkspaceChangesList Name = "changes.list"
	WorkspaceDiffGet     Name = "changes.diff"
	workspaceFilesSearch Name = "files.search"
	workspaceFilesList   Name = "files.list"
	workspaceFilesRead   Name = "files.read"
)

func registerWorkspace(registry *Registry) {
	registerTaskWorktrees(registry)
	registry.query(MethodMeta{
		Name: WorkspacesResolve, GoName: "ResolveWorkspace",
		Errors: []string{protocol.ErrWorkspaceUnavailable.Error(), protocol.ErrPathForbidden.Error()},
	}, func(service interface {
		ResolveWorkspace(context.Context, protocol.ResolveWorkspaceRequest) (*protocol.Workspace, error)
	}, ctx context.Context, request protocol.ResolveWorkspaceRequest) (*protocol.Workspace, error) {
		return service.ResolveWorkspace(ctx, request)
	})

	registry.query(MethodMeta{Name: workspacesList, GoName: "ListWorkspaces"},
		func(service interface {
			ListWorkspaces(context.Context, protocol.ListWorkspacesRequest) (*protocol.Page[protocol.Workspace], error)
		}, ctx context.Context, request protocol.ListWorkspacesRequest) (*protocol.Page[protocol.Workspace], error) {
			return service.ListWorkspaces(ctx, request)
		})

	registry.query(MethodMeta{
		Name: WorkspaceCheckoutGet, GoName: "GetWorkspaceCheckout",
		Errors:          []string{protocol.ErrWorkspaceUnavailable.Error(), protocol.ErrVcsUnavailable.Error()},
		CapabilityRules: requires(protocol.FeatureGit),
	}, func(service interface {
		GetWorkspaceCheckout(context.Context, protocol.WorkspaceQuery) (*protocol.WorkspaceCheckoutResult, error)
	}, ctx context.Context, request protocol.WorkspaceQuery) (*protocol.WorkspaceCheckoutResult, error) {
		return service.GetWorkspaceCheckout(ctx, request)
	})

	registry.query(MethodMeta{
		Name: WorkspaceChangesList, GoName: "ListWorkspaceFileChanges",
		Errors: []string{protocol.ErrWorkspaceUnavailable.
			Error(), protocol.ErrVcsUnavailable.
			Error(),
		},
		CapabilityRules: requires(protocol.FeatureGit),
	}, func(service interface {
		ListWorkspaceFileChanges(context.Context, protocol.WorkspaceQuery) (*protocol.List[protocol.WorkspaceFileChange], error)
	}, ctx context.Context, request protocol.WorkspaceQuery) (*protocol.List[protocol.WorkspaceFileChange], error) {
		return service.ListWorkspaceFileChanges(ctx, request)
	})

	registry.query(MethodMeta{
		Name: WorkspaceDiffGet, GoName: "GetWorkspaceDiff",
		Errors: []string{protocol.ErrWorkspaceUnavailable.
			Error(), protocol.ErrVcsUnavailable.
			Error(), protocol.ErrPathForbidden.
			Error(),
		},
		CapabilityRules: requires(protocol.FeatureGit),
	}, func(service interface {
		GetWorkspaceDiff(context.Context, protocol.GetDiffRequest) (*protocol.Diff, error)
	}, ctx context.Context, request protocol.GetDiffRequest) (*protocol.Diff, error) {
		return service.GetWorkspaceDiff(ctx, request)
	})

	registry.query(MethodMeta{
		Name: workspaceFilesSearch, GoName: "SearchWorkspaceFiles",
		Errors: []string{protocol.ErrWorkspaceUnavailable.
			Error(), protocol.ErrPathForbidden.
			Error(),
		},
	}, func(service interface {
		GrepWorkspace(context.Context, protocol.GrepRequest) (*protocol.GrepResult, error)
	}, ctx context.Context, request protocol.GrepRequest) (*protocol.GrepResult, error) {
		return service.GrepWorkspace(ctx, request)
	})

	registry.query(MethodMeta{
		Name: workspaceFilesList, GoName: "ListWorkspaceFiles",
		Errors: []string{protocol.ErrWorkspaceUnavailable.
			Error(), protocol.ErrPathForbidden.
			Error(),
		},
	}, func(service interface {
		ListWorkspaceFiles(context.Context, protocol.ListFilesRequest) (*protocol.FileListPage, error)
	}, ctx context.Context, request protocol.ListFilesRequest) (*protocol.FileListPage, error) {
		return service.ListWorkspaceFiles(ctx, request)
	})

	registry.query(MethodMeta{
		Name: workspaceFilesRead, GoName: "ReadWorkspaceFile",
		Errors: []string{protocol.ErrWorkspaceUnavailable.
			Error(), protocol.ErrPathForbidden.
			Error(), protocol.ErrWorkspaceFileNotFound.Error(), protocol.ErrUnsupportedMime.
			Error(),
		},
	}, func(service interface {
		ReadWorkspaceFile(context.Context, protocol.ReadFileRequest) (*protocol.FileContent, error)
	}, ctx context.Context, request protocol.ReadFileRequest) (*protocol.FileContent, error) {
		return service.ReadWorkspaceFile(ctx, request)
	})
}
