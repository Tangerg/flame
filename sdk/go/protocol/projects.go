package protocol

import (
	"time"
)

type Project struct {
	ID           string    `json:"id"`
	Version      string    `json:"version"`
	Name         string    `json:"name"`
	Instructions string    `json:"instructions"`
	Archived     bool      `json:"archived"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}
type ListProjectsRequest struct {
	PageQuery
	Archived *bool  `json:"archived,omitzero"`
	Search   string `json:"search,omitempty"`
}
type GetProjectRequest struct {
	ProjectID string `json:"projectId"`
}

type CreateProjectRequest struct {
	Name         string `json:"name"`
	Instructions string `json:"instructions,omitempty"`
}

type UpdateProjectRequest struct {
	ProjectID    string  `json:"projectId"`
	Version      string  `json:"version"`
	Name         *string `json:"name,omitzero"`
	Instructions *string `json:"instructions,omitzero"`
	Archived     *bool   `json:"archived,omitzero"`
}
type Trigger struct {
	TriggerRef
	Title        string        `json:"title"`
	Restrictions *Restrictions `json:"restrictions,omitzero"`
}

type Restrictions struct {
	Tools         *[]ToolID `json:"tools,omitzero"`
	ReadOnly      bool      `json:"readOnly,omitzero"`
	MaxModelCalls *int64    `json:"maxModelCalls,omitzero"`
}

type BackgroundPolicy struct {
	Version      string `json:"version"`
	Paused       bool   `json:"paused"`
	MaxActive    int    `json:"maxActive"`
	MaxDailyRuns int    `json:"maxDailyRuns"`
}
type SetBackgroundPolicyRequest struct {
	ProjectID string           `json:"projectId"`
	Policy    BackgroundPolicy `json:"policy"`
}
type GetBackgroundRequest struct {
	PageQuery
	ProjectID string `json:"projectId"`
}
type BackgroundRun struct {
	Trigger TriggerRef `json:"trigger"`
	// Title is what the source called the work when it was admitted.
	Title      string    `json:"title"`
	SessionID  string    `json:"sessionId"`
	RunID      string    `json:"runId"`
	Status     RunStatus `json:"status"`
	Outcome    *Outcome  `json:"outcome,omitzero"`
	AdmittedAt time.Time `json:"admittedAt"`
}
type Background struct {
	Policy        BackgroundPolicy    `json:"policy"`
	Active        int                 `json:"active"`
	AdmittedToday int                 `json:"admittedToday"`
	DailyResetAt  time.Time           `json:"dailyResetAt"`
	Recent        Page[BackgroundRun] `json:"recent"`
}
