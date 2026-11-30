package protocol

import (
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/background"
)

type Project struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Instructions string    `json:"instructions,omitempty"`
	Archived     bool      `json:"archived,omitzero"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	Revision     uint64    `json:"revision"`
}

type ListProjectsRequest struct {
	PageQuery
	Archived *bool `json:"archived,omitzero"`
}

type GetProjectRequest struct {
	ProjectID string `json:"projectId"`
}

type CreateProjectRequest struct {
	Name         string `json:"name"`
	Instructions string `json:"instructions,omitempty"`
}

type UpdateProjectRequest struct {
	ProjectID        string  `json:"projectId"`
	ExpectedRevision uint64  `json:"expectedRevision"`
	Name             *string `json:"name,omitzero"`
	Instructions     *string `json:"instructions,omitzero"`
	Archived         *bool   `json:"archived,omitzero"`
}

//flame:enum
type SessionProjectChangeType string

const (
	SessionProjectSet   SessionProjectChangeType = "set"
	SessionProjectClear SessionProjectChangeType = "clear"
)

type SessionProjectChange struct {
	Type      SessionProjectChangeType `json:"type"`
	ProjectID string                   `json:"projectId,omitempty"`
}

// BackgroundEvent identifies a version of an event within an installation.
// Name is assigned by that installation and remains stable across releases.
type BackgroundEvent struct {
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	ID        string `json:"id"`
	Version   string `json:"version"`
	Title     string `json:"title"`
}

type BackgroundTrigger struct {
	BackgroundEvent
	Restrictions *background.Restrictions `json:"restrictions,omitzero"`
}

type BackgroundSource struct {
	BackgroundEvent
	InstallationID string `json:"installationId"`
	ReleaseDigest  string `json:"releaseDigest"`
	Backend        string `json:"backend"`
}

type ProjectBackgroundPolicy struct {
	Revision     int64    `json:"revision"`
	Paused       bool     `json:"paused"`
	MaxActive    int      `json:"maxActive"`
	MaxDailyRuns int      `json:"maxDailyRuns"`
	PullRequests []string `json:"pullRequests"`
}

type SetProjectBackgroundPolicyRequest struct {
	ProjectID string                  `json:"projectId"`
	Policy    ProjectBackgroundPolicy `json:"policy"`
}

type ProjectBackgroundRun struct {
	Source     BackgroundSource `json:"source"`
	SessionID  string           `json:"sessionId"`
	RunID      string           `json:"runId"`
	Status     string           `json:"status"`
	Outcome    string           `json:"outcome,omitempty"`
	AdmittedAt time.Time        `json:"admittedAt"`
}

type ProjectBackgroundActivity struct {
	Policy   ProjectBackgroundPolicy `json:"policy"`
	Active   int                     `json:"active"`
	Admitted int                     `json:"admitted"`
	Recent   []ProjectBackgroundRun  `json:"recent"`
}
