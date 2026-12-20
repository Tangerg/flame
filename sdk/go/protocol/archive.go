package protocol

import (
	"encoding/json/jsontext"
	"time"

	"github.com/Tangerg/scope/core/content"
)

const ArchiveRevision = "flame.archive.1"
const ArchiveFormat = "flame.session"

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
	ID             string        `json:"id"`
	Title          string        `json:"title"`
	CreatedAt      time.Time     `json:"createdAt"`
	UpdatedAt      time.Time     `json:"updatedAt"`
	WorkspaceLabel string        `json:"workspaceLabel,omitempty"`
	ProjectLabel   string        `json:"projectLabel,omitempty"`
	Isolated       bool          `json:"isolated"`
	Favorite       bool          `json:"favorite"`
	Model          *SessionModel `json:"model,omitzero"`
}

type ArchiveRun struct {
	Steps            int          `json:"steps,omitzero"`
	ActiveMS         string       `json:"activeMs,omitempty"`
	ID               string       `json:"id"`
	RootRunID        string       `json:"rootRunId"`
	ParentRunID      string       `json:"parentRunId,omitempty"`
	SpawnedByItemID  string       `json:"spawnedByItemId,omitempty"`
	OpeningItemID    string       `json:"openingItemId,omitempty"`
	Model            SessionModel `json:"model"`
	Options          RunSettings  `json:"options"`
	Outcome          Outcome      `json:"outcome"`
	Usage            TokenUsage   `json:"usage"`
	StartedAt        time.Time    `json:"startedAt"`
	EndedAt          time.Time    `json:"endedAt"`
	MessageMark      string       `json:"messageMark,omitempty"`
	RequiredFeatures []string     `json:"requiredFeatures"`
	ContextTokens    string       `json:"contextTokens,omitempty"`
	Effects          []Effect     `json:"effects"`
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

	// A closed prompt has no open Request to supply its field definitions.
	Fields          []QuestionField `json:"fields,omitzero"`
	Proposal        *Plan           `json:"proposal,omitzero"`
	DroppedMessages int             `json:"droppedMessages,omitzero"`
}

type ModelMessage struct {
	Index     string         `json:"index"`
	RootRunID string         `json:"rootRunId"`
	ItemID    string         `json:"itemId,omitempty"`
	Role      string         `json:"role"`
	Payload   jsontext.Value `json:"payload"`
}

type ArchiveResult struct {
	ItemID       string         `json:"itemId"`
	Invocation   jsontext.Value `json:"invocation"`
	Tool         ToolID         `json:"tool"`
	Result       jsontext.Value `json:"result"`
	BodySHA      string         `json:"bodySha,omitempty"`
	ModelOnlySHA string         `json:"modelOnlySha,omitempty"`
}
