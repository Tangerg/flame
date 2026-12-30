package protocol

import "time"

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
	Session        `json:"session"`
	Preferences    Preferences     `json:"preferences"`
	Defaults       SessionDefaults `json:"defaults"`
	Activity       SessionStatus   `json:"activity"`
	ActiveRootID   string          `json:"activeRootId,omitempty"`
	LastRoot       *SettledRoot    `json:"lastRoot,omitzero"`
	OpenRequests   int             `json:"openRequests"`
	HasFailedChild bool            `json:"hasFailedChild"`
}

type SettledRoot struct {
	ID      string  `json:"id"`
	Ordinal string  `json:"ordinal"`
	Outcome Outcome `json:"outcome"`
	// Inherited roots remain in history but do not represent new work here.
	Inherited bool `json:"inherited"`
}

func (c SessionCard) LastRootID() string {
	if c.LastRoot == nil {
		return ""
	}
	return c.LastRoot.ID
}

type SessionInfo struct {
	AnnotationCount string `json:"annotationCount"`
	SessionCard     `json:"card"`
	Current         Current `json:"current"`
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
	SessionID string `json:"sessionId"`
	// RootRunID selects the tree for history and previews. Session information
	// and open requests remain complete. Pass this ID as RunID to ListItems.
	RootRunID       string `json:"rootRunId,omitempty"`
	IncludeChildren *bool  `json:"includeChildren,omitzero"`
	ItemLimit       *int   `json:"itemLimit,omitzero"`
	ItemReadWindow
}

// SessionView is all that a client shows of a session, read at one point. Its
// items are the newest ones and older ones that can still change, newest
// first. Apply and Extend share unchanged records and slices. Treat the view,
// changes and pages as immutable.
type SessionView struct {
	Info     SessionInfo `json:"info"`
	Items    ItemPage    `json:"items"`
	Requests []Request   `json:"requests"`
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
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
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
