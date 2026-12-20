package protocol

import "time"

const MaximumArchiveBytes = 64 << 20

//flame:enum
type ExportFormat string

const (
	ExportArchive    ExportFormat = "archive"
	ExportTrajectory ExportFormat = "trajectory"
	ExportMarkdown   ExportFormat = "markdown"
)

type ExportHistoryRequest struct {
	SessionKey
	Format          ExportFormat `json:"format"`
	IncludeChildren bool         `json:"includeChildren,omitzero"`
}
type Exported struct {
	SessionKey
	Format       ExportFormat `json:"format"`
	ThroughRunID string       `json:"throughRunId,omitempty"`
	File         Content      `json:"file"`
	CreatedAt    time.Time    `json:"createdAt"`
}

//flame:enum
type RestoreMode string

const (
	RestoreCreate  RestoreMode = "create"
	RestoreReplace RestoreMode = "replace"
)

type PreviewRestoreRequest struct {
	Ref         string      `json:"ref"`
	SHA256      string      `json:"sha256"`
	WorkspaceID string      `json:"workspaceId"`
	Mode        RestoreMode `json:"mode"`
	Existing    *SessionKey `json:"existing,omitzero"`
}
type RestorePreview struct {
	PreviewRestoreRequest
	Preview    Preview  `json:"preview"`
	SessionID  string   `json:"sessionId"`
	Roots      int      `json:"roots"`
	Items      int      `json:"items"`
	Unresolved []Effect `json:"unresolved"`
	BlockedBy  []string `json:"blockedBy"`
}
type Confirmation struct {
	Preview Preview `json:"preview"`
}
type Restored struct {
	Session    Session  `json:"session"`
	Roots      int      `json:"roots"`
	Items      int      `json:"items"`
	Plan       *PlanRef `json:"plan,omitzero"`
	Unresolved []Effect `json:"unresolved"`
}
