package protocol

import "time"

//flame:enum
type BoundaryPosition string

const (
	BoundaryBeginning BoundaryPosition = "beginning"
	BoundaryBefore    BoundaryPosition = "before"
	BoundaryThrough   BoundaryPosition = "through"
	BoundaryLatest    BoundaryPosition = "latest"
)

type Boundary struct {
	Position BoundaryPosition `json:"position"`
	RunID    string           `json:"runId,omitempty"`
}

//flame:enum
type HistoryKind string

const (
	HistoryFork     HistoryKind = "fork"
	HistoryRollback HistoryKind = "rollback"
)

//flame:enum
type RollbackScope string

const (
	RollbackHistory         RollbackScope = "history"
	RollbackFiles           RollbackScope = "files"
	RollbackHistoryAndFiles RollbackScope = "historyAndFiles"
)

type HistoryProposal struct {
	SessionKey
	Boundary      Boundary            `json:"boundary"`
	Kind          HistoryKind         `json:"kind"`
	SourceVersion string              `json:"sourceVersion,omitzero"`
	Destination   *SessionDestination `json:"destination,omitzero"`
	NewTask       bool                `json:"newTask,omitzero"`
	Scope         RollbackScope       `json:"scope,omitzero"`
}
type ForkCheckout struct {
	Source      Checkout `json:"source"`
	PlannedRoot Root     `json:"plannedRoot"`
	Patch       Content  `json:"patch"`
}

type HistoryPreview struct {
	Preview       Preview         `json:"preview"`
	Proposal      HistoryProposal `json:"proposal"`
	Retained      int             `json:"retained"`
	Removed       int             `json:"removed"`
	AffectedRoots []string        `json:"affectedRoots"`
	Attachments   int             `json:"attachments"`
	Files         *Comparison     `json:"files,omitzero"`
	Worktree      *ForkCheckout   `json:"worktree,omitzero"`
	OpeningItemID string          `json:"openingItemId,omitempty"`
	Manifest      *Content        `json:"manifest,omitzero"`
}
type Forked struct {
	Session      Session    `json:"session"`
	Source       SessionKey `json:"source"`
	ThroughRunID string     `json:"throughRunId,omitempty"`
	Remap        Content    `json:"remap"`
}

//flame:enum
type IdentityKind string

const (
	MapSession IdentityKind = "session"
	MapRun     IdentityKind = "run"
	MapItem    IdentityKind = "item"
	MapRequest IdentityKind = "request"
	MapPlan    IdentityKind = "plan"
)

type IdentityMap struct {
	Kind     IdentityKind `json:"kind"`
	Original string       `json:"original"`
	Copy     string       `json:"copy"`
}
type HistoryOperationRequest struct {
	SessionID   string `json:"sessionId"`
	OperationID string `json:"operationId"`
}
type RestoredDraft struct {
	ID            string    `json:"id"`
	RunID         string    `json:"runId"`
	OpeningItemID string    `json:"openingItemId"`
	Blocks        []Block   `json:"blocks"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

//flame:enum
type DraftUnavailable string

const (
	DraftExpired   DraftUnavailable = "expired"
	DraftRemoved   DraftUnavailable = "removed"
	DraftNoOpening DraftUnavailable = "noOpening"
)

type RollbackResult struct {
	Maintenance Maintenance      `json:"maintenance"`
	Draft       *RestoredDraft   `json:"draft,omitzero"`
	Unavailable DraftUnavailable `json:"unavailable,omitzero"`
}
