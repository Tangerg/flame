package protocol

import (
	"encoding/json/jsontext"
	"time"
)

//flame:enum
type InputKind string

const (
	InputText       InputKind = "text"
	InputImage      InputKind = "image"
	InputAttachment InputKind = "attachment"
)

type InputBlock struct {
	Kind   InputKind `json:"kind"`
	Text   string    `json:"text,omitempty"`
	Ref    string    `json:"ref,omitempty"`
	SHA256 string    `json:"sha256,omitempty"`
	Alt    string    `json:"alt,omitempty"`
}

//flame:enum
type BlockKind string

const (
	BlockText       BlockKind = "text"
	BlockImage      BlockKind = "image"
	BlockAttachment BlockKind = "attachment"
	BlockLink       BlockKind = "link"
	BlockExcerpt    BlockKind = "excerpt"
	BlockRestricted BlockKind = "restricted"
)

type Block struct {
	Kind    BlockKind `json:"kind"`
	Text    string    `json:"text,omitempty"`
	Content *Content  `json:"content,omitzero"`
	URL     string    `json:"url,omitempty"`
	Label   string    `json:"label,omitempty"`
	Reason  string    `json:"reason,omitempty"`
}

//flame:enum
type ItemKind string

const (
	ItemUser       ItemKind = "user"
	ItemAssistant  ItemKind = "assistant"
	ItemTool       ItemKind = "tool"
	ItemQuestion   ItemKind = "question"
	ItemPlanReview ItemKind = "planReview"
	ItemNotice     ItemKind = "notice"
	ItemCompaction ItemKind = "compaction"
)

//flame:enum
type ItemState string

const (
	ItemOpen     ItemState = "open"
	ItemSettled  ItemState = "settled"
	ItemFailed   ItemState = "failed"
	ItemCanceled ItemState = "canceled"
)

type Item struct {
	SessionKey
	ID         string          `json:"id"`
	RunID      string          `json:"runId"`
	Ordinal    string          `json:"ordinal"`
	Revision   string          `json:"revision"`
	Kind       ItemKind        `json:"kind"`
	State      ItemState       `json:"state"`
	CreatedAt  time.Time       `json:"createdAt"`
	FinishedAt time.Time       `json:"finishedAt,omitzero"`
	Body       ItemBody        `json:"body"`
	Feedback   *FeedbackTarget `json:"feedback,omitzero"`
}

type FeedbackTarget struct {
	Ref     Ref      `json:"ref"`
	Digest  string   `json:"digest"`
	Sources []Source `json:"sources"`
}

//flame:enum
type ItemBodyType string

const (
	BodyMessage    ItemBodyType = "message"
	BodyTool       ItemBodyType = "tool"
	BodyPrompt     ItemBodyType = "prompt"
	BodyNotice     ItemBodyType = "notice"
	BodyCompaction ItemBodyType = "compaction"
	BodyDeferred   ItemBodyType = "deferred"
	BodyRestricted ItemBodyType = "restricted"
)

type ItemBody struct {
	Type          ItemBodyType   `json:"type"`
	Blocks        []Block        `json:"blocks,omitzero"`
	Delivery      *Delivery      `json:"delivery,omitzero"`
	Phase         MessagePhase   `json:"phase,omitempty"`
	Summary       string         `json:"summary,omitempty"`
	Tool          *ToolID        `json:"tool,omitzero"`
	Title         string         `json:"title,omitempty"`
	Target        *string        `json:"target,omitzero"`
	Arguments     jsontext.Value `json:"arguments,omitzero"`
	Decisions     []Resolution   `json:"decisions,omitzero"`
	Result        []Block        `json:"result,omitzero"`
	Structured    jsontext.Value `json:"structured,omitzero"`
	ResultRef     *Content       `json:"resultRef,omitzero"`
	ChildIDs      []string       `json:"childIds,omitzero"`
	Effects       []Effect       `json:"effects,omitzero"`
	Problem       *FailureData   `json:"problem,omitzero"`
	Prompt        string         `json:"prompt,omitempty"`
	Plan          *PlanRef       `json:"plan,omitzero"`
	Level         string         `json:"level,omitempty"`
	Code          string         `json:"code,omitempty"`
	Message       string         `json:"message,omitempty"`
	Related       *Ref           `json:"related,omitzero"`
	ThroughItemID string         `json:"throughItemId,omitempty"`
	Reason        string         `json:"reason,omitempty"`
	Content       *Content       `json:"content,omitzero"`
	Preview       string         `json:"preview,omitempty"`
}

type ListItemsRequest struct {
	SessionKey
	PageQuery
	ItemReadWindow
	RunID           string     `json:"runId,omitempty"`
	Kind            []ItemKind `json:"kind,omitempty"`
	Order           ItemOrder  `json:"order,omitempty"`
	IncludeChildren *bool      `json:"includeChildren,omitzero"`
}

type ListResultsRequest struct {
	PageQuery
	Tool            ToolID    `json:"tool"`
	SessionID       string    `json:"sessionId,omitempty"`
	HistoryID       string    `json:"historyId,omitempty"`
	RunID           string    `json:"runId,omitempty"`
	IncludeChildren *bool     `json:"includeChildren,omitzero"`
	Order           ItemOrder `json:"order,omitempty"`
}

type ResultRecord struct {
	SessionKey
	ItemID     string         `json:"itemId"`
	Tool       ToolID         `json:"tool"`
	Blocks     []Block        `json:"blocks"`
	Structured jsontext.Value `json:"structured,omitzero"`
	Content    *Content       `json:"content,omitzero"`
	ModelOnly  *Content       `json:"modelOnly,omitzero"`
	Effects    []Effect       `json:"effects"`
}
