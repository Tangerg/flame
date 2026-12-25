package protocol

import (
	"encoding/json/jsontext"
	"time"
)

//flame:enum
type SessionStatus string

const (
	SessionStatusRunning    SessionStatus = "running"
	SessionStatusWaiting    SessionStatus = "waiting"
	SessionStatusIdle       SessionStatus = "idle"
	SessionStatusStopping   SessionStatus = "stopping"
	SessionStatusRecovering SessionStatus = "recovering"
)

type Session struct {
	ID             string    `json:"id"`
	HistoryID      string    `json:"historyId"`
	Version        string    `json:"version"`
	Title          string    `json:"title"`
	WorkspaceID    string    `json:"workspaceId,omitempty"`
	ProjectID      string    `json:"projectId,omitempty"`
	Isolated       bool      `json:"isolated"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	LastActivityAt time.Time `json:"lastActivityAt"`
}

type SessionCard struct {
	Session         `json:"session"`
	Favorite        bool          `json:"favorite"`
	Activity        SessionStatus `json:"activity"`
	ActiveRootID    string        `json:"activeRootId,omitempty"`
	LastRootID      string        `json:"lastRootId,omitempty"`
	LastRootOutcome *Outcome      `json:"lastRootOutcome,omitzero"`
	OpenRequests    int           `json:"openRequests"`
	HasFailedChild  bool          `json:"hasFailedChild"`
}

type SessionInfo struct {
	AnnotationCount string `json:"annotationCount"`
	SessionCard     `json:"card"`
	Preferences     Preferences     `json:"preferences"`
	Defaults        SessionDefaults `json:"defaults"`
	Current         Current         `json:"current"`
}

type ListSessionsRequest struct {
	PageQuery
	Favorite       *bool         `json:"favorite,omitzero"`
	Activity       SessionStatus `json:"activity,omitempty"`
	HasFailedChild *bool         `json:"hasFailedChild,omitzero"`
	Search         string        `json:"search,omitempty"`
	IDPrefix       string        `json:"idPrefix,omitempty"`
	WorkspaceID    string        `json:"workspaceId,omitempty"`
	ProjectID      string        `json:"projectId,omitempty"`
}

type GetSessionRequest struct {
	SessionID string `json:"sessionId"`
}

type GetSessionSnapshotRequest struct {
	SessionID       string `json:"sessionId"`
	IncludeChildren *bool  `json:"includeChildren,omitzero"`
	ItemLimit       *int   `json:"itemLimit,omitzero"`
	ItemReadWindow
}

type SessionView struct {
	Info     SessionInfo    `json:"info"`
	Items    Page[Item]     `json:"items"`
	Inputs   Page[Delivery] `json:"inputs"`
	Requests Page[Request]  `json:"requests"`
	Cursor   string         `json:"cursor"`
}

type AcknowledgeEffectsRequest struct {
	SessionKey
	EffectIDs []string `json:"effectIds"`
}

type AcknowledgedEffects struct {
	Effects []Effect `json:"effects"`
}

type DeleteSessionRequest struct {
	SessionKey
	Version              string  `json:"version"`
	ExpectedLatestRootID *string `json:"expectedLatestRootId" wire:"nullable"`
}

type Removed struct {
	ID        string    `json:"id"`
	RemovedAt time.Time `json:"removedAt"`
}

type CreateSessionRequest struct {
	SessionDestination
	Model *SessionModel `json:"model,omitzero"`
}

type SessionDestination struct {
	WorkspaceID string `json:"workspaceId,omitempty"`
	ProjectID   string `json:"projectId,omitempty"`
	Title       string `json:"title,omitempty"`
	Isolated    *bool  `json:"isolated,omitzero"`
}

type Preferences struct {
	Version  string `json:"version"`
	Favorite bool   `json:"favorite"`
}

type SetFavoriteRequest struct {
	SessionID string `json:"sessionId"`
	Preferences
}

type SessionModel struct {
	Provider        string         `json:"provider"`
	Model           string         `json:"model"`
	ReasoningEffort string         `json:"reasoningEffort,omitempty"`
	Options         jsontext.Value `json:"options,omitzero"`
}

type SessionDefaults struct {
	Version       string        `json:"version"`
	Model         *SessionModel `json:"model,omitzero"`
	MaxModelCalls int64         `json:"maxModelCalls,omitzero"`
}

type SetSessionDefaultsRequest struct {
	SessionID     string                   `json:"sessionId"`
	Version       string                   `json:"version"`
	Model         PatchValue[SessionModel] `json:"model,omitzero"`
	MaxModelCalls PatchValue[int64]        `json:"maxModelCalls,omitzero"`
}

type UpdateSessionRequest struct {
	SessionID   string             `json:"sessionId"`
	Version     string             `json:"version"`
	Title       *string            `json:"title,omitzero"`
	WorkspaceID PatchValue[string] `json:"workspaceId,omitzero"`
	ProjectID   PatchValue[string] `json:"projectId,omitzero"`
	Isolated    *bool              `json:"isolated,omitzero"`
}
