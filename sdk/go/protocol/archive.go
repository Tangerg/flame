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
// Items appear in recording order. Local ordinals and revisions stay in their store.
// Applied inputs live on their user Items. Sequence orders them together with
// the steers accepted before a Run ended without applying them.
type Archive struct {
	Format          string         `json:"format"`
	Revision        string         `json:"revision"`
	ExportedAt      time.Time      `json:"exportedAt"`
	Session         ArchiveSession `json:"session"`
	Runs            []ArchiveRun   `json:"runs"`
	Items           []ArchiveItem  `json:"items"`
	UnappliedInputs []InputRecord  `json:"unappliedInputs"`
	Plan            *Plan          `json:"plan,omitzero"`
	Blobs           []ArchiveBlob  `json:"blobs"`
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
	ActiveMS        string         `json:"activeMs,omitempty"`
	ID              string         `json:"id"`
	RootRunID       string         `json:"rootRunId"`
	ParentRunID     string         `json:"parentRunId,omitempty"`
	SpawnedByItemID string         `json:"spawnedByItemId,omitempty"`
	Compaction      *RunCompaction `json:"compaction,omitzero"`
	Model           SessionModel   `json:"model"`
	Options         RunSettings    `json:"options"`
	Outcome         Outcome        `json:"outcome"`
	Usage           UsageSummary   `json:"usage"`
	StartedAt       time.Time      `json:"startedAt"`
	EndedAt         time.Time      `json:"endedAt"`
	// A root carries its ordered model messages, even when the list is empty.
	Messages         []jsontext.Value `json:"messages,omitzero"`
	RequiredFeatures []string         `json:"requiredFeatures"`
	ContextTokens    string           `json:"contextTokens,omitempty"`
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
	Kind       ItemKind           `json:"kind"`
	State      ItemState          `json:"state"`
	CreatedAt  time.Time          `json:"createdAt"`
	FinishedAt time.Time          `json:"finishedAt"`
	Body       ItemBody           `json:"body"`

	Invocation *ArchiveInvocation `json:"invocation,omitzero"`
	Compaction *ArchiveCompaction `json:"compaction,omitzero"`
}

type ArchiveCompaction struct {
	CoveredMessages int              `json:"coveredMessages"`
	Replay          []jsontext.Value `json:"replay,omitempty"`
}

// An archive stores the recorded output on its invocation. The Item body
// carries the Tool, its title, the proposal and any approved edit.
type ArchiveInvocation struct {
	Name       string `json:"name"`
	Rejected   string `json:"rejected,omitempty"`
	DurationNS string `json:"durationNs,omitempty"`
	// Output is the recorded Scope Tool output, without the live display
	// blocks. An empty object means no content. Omission means no result.
	Output  jsontext.Value  `json:"output,omitzero"`
	Offload *ArchiveOffload `json:"offload,omitzero"`
}

// An offload is the complete text behind a preview. ModelOnly keeps that
// text separate from the result the user sees.
type ArchiveOffload struct {
	ID        string    `json:"id"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"createdAt"`
	ModelOnly bool      `json:"modelOnly"`
}
