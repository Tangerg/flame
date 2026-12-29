package protocol

import (
	"time"
)

type WorkspaceRequest struct {
	WorkspaceID string `json:"workspaceId"`
}

type Checkout struct {
	WorkspaceID    string    `json:"workspaceId"`
	Revision       string    `json:"revision"`
	RepositoryID   string    `json:"repositoryId"`
	Branch         string    `json:"branch,omitempty"`
	Head           string    `json:"head,omitempty"`
	Detached       bool      `json:"detached"`
	Linked         bool      `json:"linked"`
	Dirty          bool      `json:"dirty"`
	UpstreamBranch string    `json:"upstreamBranch,omitempty"`
	UpstreamURL    string    `json:"upstreamUrl,omitempty"`
	ObservedAt     time.Time `json:"observedAt"`
}

//flame:enum
type LocatorKind string

const (
	LocatorDefault    LocatorKind = "default"
	LocatorHostPath   LocatorKind = "hostPath"
	LocatorRoot       LocatorKind = "root"
	LocatorRepository LocatorKind = "repository"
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
