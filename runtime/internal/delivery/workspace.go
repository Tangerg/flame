package delivery

import (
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
	workspaceFilesPaths  Name = "files.paths"
	workspaceFilesRead   Name = "files.read"
)

func registerWorkspace(registry *Registry) {
	registerTaskWorktrees(registry)
	registry.query(MethodMeta{
		Name: WorkspacesResolve, GoName: "ResolveWorkspace",
		Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable, protocol.ErrPathForbidden},
	}, (*Handler).ResolveWorkspace)

	registry.query(MethodMeta{Name: workspacesList, GoName: "ListWorkspaces"},
		(*Handler).ListWorkspaces)

	registry.query(MethodMeta{Name: WorkspaceCheckoutGet, GoName: "GetWorkspaceCheckout", ResultNullable: true,
		Errors:          []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable},
		CapabilityRules: requires(protocol.FeatureGit)}, (*Handler).GetWorkspaceCheckout)
	registry.query(MethodMeta{Name: WorkspaceChangesList, GoName: "ListChanges",
		Errors:          []protocol.ProblemKind{protocol.ErrVcsUnavailable, protocol.ErrWorkspaceChanged},
		CapabilityRules: requires(protocol.FeatureGit)}, (*Handler).ListChanges)
	registry.query(MethodMeta{Name: WorkspaceDiffGet, GoName: "GetDiff",
		Errors:          []protocol.ProblemKind{protocol.ErrVcsUnavailable, protocol.ErrWorkspaceChanged, protocol.ErrChangeInvalid},
		CapabilityRules: requires(protocol.FeatureGit)}, (*Handler).GetDiff)

	fileErrors := []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrWorkspaceUnavailable, protocol.ErrWorkspaceChanged, protocol.ErrPathForbidden}
	registry.query(MethodMeta{Name: workspaceFilesSearch, GoName: "SearchFiles", Errors: fileErrors}, (*Handler).SearchFiles)
	registry.query(MethodMeta{Name: workspaceFilesList, GoName: "ListFiles", Errors: fileErrors}, (*Handler).ListFiles)
	registry.query(MethodMeta{Name: workspaceFilesPaths, GoName: "ListFilePaths", Errors: fileErrors}, (*Handler).ListFilePaths)
	registry.query(MethodMeta{Name: workspaceFilesRead, GoName: "ReadFile", Errors: append(fileErrors, protocol.ErrMediaUnsupported)}, (*Handler).ReadFile)
}
