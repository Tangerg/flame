package protocol

import (
	"encoding/json/jsontext"
	"time"

	"github.com/Tangerg/scope/core/content"
)

const ArchiveFormat = "flame.session"

// Archive is one exported Session. Its revision is the Protocol version of the Runtime that
// wrote it. The contract decides whether it can be read, the revision only explains a refusal.
// Runs preserve admission order with each tree together and parents before children.
type Archive struct {
	Format      string          `json:"format"`
	Revision    string          `json:"revision"`
	ExportedAt  time.Time       `json:"exportedAt"`
	Session     ArchiveSession  `json:"session"`
	Runs        []ArchiveRun    `json:"runs"`
	Items       []ArchiveItem   `json:"items"`
	Messages    []ModelMessage  `json:"messages"`
	ToolResults []ArchiveResult `json:"toolResults"`
	Inputs      []InputRecord   `json:"inputs"`
	Plan        *Plan           `json:"plan,omitzero"`
	Blobs       []ArchiveBlob   `json:"blobs"`
}

type ArchiveSession struct {
	InheritedThrough string        `json:"inheritedThrough,omitempty"`
	ID               string        `json:"id"`
	Title            string        `json:"title"`
	CreatedAt        time.Time     `json:"createdAt"`
	UpdatedAt        time.Time     `json:"updatedAt"`
	WorkspaceLabel   string        `json:"workspaceLabel,omitempty"`
	Isolated         bool          `json:"isolated"`
	Favorite         bool          `json:"favorite"`
	Model            *SessionModel `json:"model,omitzero"`
}

type ArchiveRun struct {
	ActiveMS         string         `json:"activeMs,omitempty"`
	ID               string         `json:"id"`
	RootRunID        string         `json:"rootRunId"`
	ParentRunID      string         `json:"parentRunId,omitempty"`
	SpawnedByItemID  string         `json:"spawnedByItemId,omitempty"`
	OpeningItemID    string         `json:"openingItemId,omitempty"`
	Compaction       *RunCompaction `json:"compaction,omitzero"`
	Model            SessionModel   `json:"model"`
	Options          RunSettings    `json:"options"`
	Outcome          Outcome        `json:"outcome"`
	Usage            UsageSummary   `json:"usage"`
	StartedAt        time.Time      `json:"startedAt"`
	EndedAt          time.Time      `json:"endedAt"`
	MessageMark      string         `json:"messageMark,omitempty"`
	RequiredFeatures []string       `json:"requiredFeatures"`
	ContextTokens    string         `json:"contextTokens,omitempty"`
}

// Block is the position of the cited text before its projected links.
type ArchiveCitations struct {
	Block  int                `json:"block"`
	Values []content.Citation `json:"values"`
}
type ArchiveItem struct {
	Citations  []ArchiveCitations `json:"citations,omitzero"`
	ID         string             `json:"id"`
	RunID      string             `json:"runId"`
	Ordinal    string             `json:"ordinal"`
	Revision   string             `json:"revision"`
	Kind       ItemKind           `json:"kind"`
	State      ItemState          `json:"state"`
	CreatedAt  time.Time          `json:"createdAt"`
	FinishedAt time.Time          `json:"finishedAt"`
	Body       ItemBody           `json:"body"`

	Compaction *ArchiveCompaction `json:"compaction,omitzero"`
}

type ArchiveCompaction struct {
	CoveredMessages int              `json:"coveredMessages"`
	Replay          []jsontext.Value `json:"replay,omitempty"`
}

type ModelMessage struct {
	Index     string         `json:"index"`
	RootRunID string         `json:"rootRunId"`
	Role      string         `json:"role"`
	Payload   jsontext.Value `json:"payload"`
}

type ArchiveResult struct {
	ItemID     string         `json:"itemId"`
	Invocation jsontext.Value `json:"invocation"`
	Tool       ToolID         `json:"tool"`
	// Output is the recorded Scope Tool output. Its details can be any
	// JSON value, including null. An empty object is an empty result.
	// Omission means no result was recorded.
	Output       jsontext.Value `json:"output,omitzero"`
	BodySHA      string         `json:"bodySha,omitempty"`
	ModelOnlySHA string         `json:"modelOnlySha,omitempty"`
}
