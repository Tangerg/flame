package protocol

import (
	"time"
)

type WorkspaceRef struct {
	Path string `json:"path"`
}

type WorkspaceCheckout struct {
	Root           string `json:"root"`
	Head           string `json:"head,omitempty"`
	Branch         string `json:"branch,omitempty"`
	UpstreamBranch string `json:"upstreamBranch,omitempty"`
	UpstreamURL    string `json:"upstreamUrl,omitempty"`
	Linked         bool   `json:"linked"`
}

type WorkspaceCheckoutResult struct {
	Checkout *WorkspaceCheckout `json:"checkout,omitzero"`
}

//flame:enum
type LocatorKind string

const (
	LocatorDefault  LocatorKind = "default"
	LocatorHostPath LocatorKind = "hostPath"
	LocatorRoot     LocatorKind = "root"
)

type Locator struct {
	Kind   LocatorKind `json:"kind"`
	Path   string      `json:"path,omitempty"`
	RootID string      `json:"rootId,omitempty"`
}
type Root struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	HostPath string `json:"hostPath,omitempty"`
}

//flame:enum
type WorkspaceKind string

const (
	WorkspaceLocal WorkspaceKind = "local"
	WorkspaceTask  WorkspaceKind = "task"
)

//flame:enum
type WorkspaceState string

const (
	WorkspaceReady        WorkspaceState = "ready"
	WorkspaceStateMissing WorkspaceState = "missing"
	WorkspaceUnavailable  WorkspaceState = "unavailable"
	WorkspaceReleased     WorkspaceState = "released"
)

type Workspace struct {
	ID                 string         `json:"id"`
	Version            string         `json:"version"`
	Name               string         `json:"name"`
	Root               Root           `json:"root"`
	Kind               WorkspaceKind  `json:"kind"`
	State              WorkspaceState `json:"state"`
	RepositoryID       string         `json:"repositoryId,omitempty"`
	SessionCount       int            `json:"sessionCount"`
	LastActiveAt       *time.Time     `json:"lastActiveAt,omitzero"`
	IsolationAvailable bool           `json:"isolationAvailable"`
}
type ResolveWorkspaceRequest struct {
	Locator Locator `json:"locator"`
}
type ListWorkspacesRequest struct {
	PageQuery
	ProjectID   string `json:"projectId,omitempty"`
	WorkspaceID string `json:"workspaceId,omitempty"`
}

type TaskWorktree struct {
	ID        string         `json:"id"`
	Workspace WorkspaceRef   `json:"workspace"`
	Source    WorkspaceRef   `json:"source"`
	Base      string         `json:"base"`
	Available bool           `json:"available"`
	Setup     *WorktreeSetup `json:"setup,omitzero"`
}

type TaskWorktreeCatalogRequest struct {
	// Workspace selects the source checkout for the active workspace.
	Workspace *WorkspaceRef `json:"workspace,omitzero"`
	// Source selects an exact source from the catalog, even after it disappears.
	Source *WorkspaceRef `json:"source,omitzero"`
}

type TaskWorktreeCatalog struct {
	Tasks   []TaskWorktree `json:"tasks"`
	Sources []WorkspaceRef `json:"sources"`
	Source  *WorkspaceRef  `json:"source,omitzero"`
}

type WorktreeSetup struct {
	Command  string `json:"command"`
	ExitCode *int   `json:"exitCode,omitzero"`
	Output   string `json:"output"`
}

type CreateTaskWorktreeRequest struct {
	Source WorkspaceRef `json:"source"`
	Base   string       `json:"base"`
	Setup  string       `json:"setup,omitempty"`
}

type TaskWorktreeRequest struct {
	ID string `json:"id"`
}

type WorktreeHandoff struct {
	Worktree TaskWorktree `json:"worktree"`
	Branch   *string      `json:"branch,omitzero"`
	Head     string       `json:"head"`
	Digest   string       `json:"digest"`
	Patch    string       `json:"patch"`
}

type ApplyWorktreeHandoffRequest struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}
