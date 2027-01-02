package protocol

import (
	"encoding/json/jsontext"
	"time"

	"github.com/Tangerg/flame/sdk/go/question"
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
}

//flame:enum
type ItemKind string

const (
	ItemUser       ItemKind = "user"
	ItemAssistant  ItemKind = "assistant"
	ItemTool       ItemKind = "tool"
	ItemQuestion   ItemKind = "question"
	ItemPlanReview ItemKind = "planReview"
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
	ID             string    `json:"id"`
	RunID          string    `json:"runId"`
	Ordinal        string    `json:"ordinal"`
	Revision       string    `json:"revision"`
	Kind           ItemKind  `json:"kind"`
	State          ItemState `json:"state"`
	CreatedAt      time.Time `json:"createdAt"`
	FinishedAt     time.Time `json:"finishedAt,omitzero"`
	Body           ItemBody  `json:"body"`
	EvidenceDigest string    `json:"evidenceDigest,omitempty"`
}

//flame:enum
type ItemBodyType string

const (
	BodyMessage    ItemBodyType = "message"
	BodyTool       ItemBodyType = "tool"
	BodyQuestion   ItemBodyType = "question"
	BodyPlanReview ItemBodyType = "planReview"
	BodyCompaction ItemBodyType = "compaction"
	BodyDeferred   ItemBodyType = "deferred"
	BodyRestricted ItemBodyType = "restricted"
)

// ItemBody holds the fields of its Type. Target names what a Tool call acts on,
// and is empty for a Tool that does not say.
type ItemBody struct {
	Type       ItemBodyType   `json:"type"`
	Blocks     []Block        `json:"blocks,omitzero"`
	Delivery   *Delivery      `json:"delivery,omitzero"`
	Phase      MessagePhase   `json:"phase,omitempty"`
	Summary    string         `json:"summary,omitempty"`
	Tool       *ToolID        `json:"tool,omitzero"`
	Title      string         `json:"title,omitempty"`
	Target     string         `json:"target,omitempty"`
	Arguments  jsontext.Value `json:"arguments,omitzero"`
	Result     []Block        `json:"result,omitzero"`
	Structured jsontext.Value `json:"structured,omitzero"`
	ResultRef  *Content       `json:"resultRef,omitzero"`
	ChildIDs   []string       `json:"childIds,omitzero"`
	Effects    []Effect       `json:"effects,omitzero"`
	Problem    *FailureData   `json:"problem,omitzero"`

	// For a call revised at approval, these replace the submitted Arguments in
	// full. The tool result records what took effect.
	EditedArguments jsontext.Value `json:"editedArguments,omitzero"`

	Asker  *question.Asker  `json:"asker,omitzero"`
	Fields []question.Field `json:"fields,omitzero"`
	Plan   *Plan            `json:"plan,omitzero"`
	// Resolution is absent while the request waits, and from a tool call that
	// never asked.
	Resolution *Resolution `json:"resolution,omitzero"`

	Content *Content `json:"content,omitzero"`
}

type ListItemsRequest struct {
	SessionKey
	PageQuery
	ItemReadWindow
	AfterOrdinal    string     `json:"afterOrdinal,omitempty"`
	RunID           string     `json:"runId,omitempty"`
	Kind            []ItemKind `json:"kind,omitempty"`
	Order           ItemOrder  `json:"order,omitempty"`
	IncludeChildren *bool      `json:"includeChildren,omitzero"`
}

// ItemPage is a page of history with what a client needs to show it.
type ItemPage struct {
	Page[Item]
	// Runs are the complete trees that the items belong to, in admission order.
	Runs []Run `json:"runs"`
	// Inputs are the messages that these Runs accepted and that are not in the
	// history, in the order of their acceptance.
	Inputs []InputRecord `json:"inputs"`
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

type ResultOriginsRequest struct {
	InvocationIDs   []string `json:"invocationIds"`
	IncludeChildren *bool    `json:"includeChildren,omitzero"`
}

// ResultOrigin locates the original published result, excluding copies made by forks.
type ResultOrigin struct {
	SessionKey
	ItemID string `json:"itemId"`
	Tool   ToolID `json:"tool"`
}

type ResultOrigins struct {
	// Keys are invocation IDs supplied by Runtime to the executing Tool.
	Origins map[string]ResultOrigin `json:"origins"`
}

type ResultRecord struct {
	SessionKey
	ItemID     string         `json:"itemId"`
	Tool       ToolID         `json:"tool"`
	Blocks     []Block        `json:"blocks"`
	Structured jsontext.Value `json:"structured,omitzero"`
	Content    *Content       `json:"content,omitzero"`
}
