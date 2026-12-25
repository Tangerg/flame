package protocol

type WatchSessionRequest struct {
	GetSessionSnapshotRequest
	After    string `json:"after,omitempty"`
	Previews *bool  `json:"previews,omitzero"`
}

//flame:enum
type WatchKind string

const (
	WatchSnapshot WatchKind = "snapshot"
	WatchReplay   WatchKind = "replay"
)

type WatchStart struct {
	Kind  WatchKind    `json:"kind"`
	View  *SessionView `json:"view,omitzero"`
	After string       `json:"after,omitempty"`
}

//flame:enum
type ViewSection string

const (
	ViewHistory  ViewSection = "history"
	ViewFeedback ViewSection = "feedback"
	ViewInputs   ViewSection = "inputs"
	ViewRequests ViewSection = "requests"
	ViewChildren ViewSection = "children"
	ViewGoal     ViewSection = "goal"
	ViewPlan     ViewSection = "plan"
	ViewActions  ViewSection = "actions"
)

type ViewChange struct {
	// The resulting item continuation travels with the batch. A history
	// invalidation replaces the first page, other batches patch it by id.
	PageContinuation
	Previous     string          `json:"previous"`
	Cursor       string          `json:"cursor"`
	Info         *SessionInfo    `json:"info,omitzero"`
	Items        []Item          `json:"items,omitempty"`
	InvalidItems []string        `json:"invalidItems,omitempty"`
	Inputs       *Page[Delivery] `json:"inputs,omitzero"`
	Requests     *Page[Request]  `json:"requests,omitzero"`
	Invalidate   []ViewSection   `json:"invalidate,omitempty"`
}

//flame:enum
type ResetReason string

const (
	ResetHistoryChanged ResetReason = "historyChanged"
	ResetDeleted        ResetReason = "deleted"
)

// SessionReset ends a watch. After a change of history a new watch shows the
// new one.
type SessionReset struct {
	Reason ResetReason `json:"reason"`
}

//flame:enum
type PreviewChannel string

const (
	PreviewText   PreviewChannel = "text"
	PreviewOutput PreviewChannel = "output"
)

type PreviewDelta struct {
	PreviewID string         `json:"previewId"`
	RunID     string         `json:"runId"`
	ItemID    string         `json:"itemId"`
	Channel   PreviewChannel `json:"channel"`
	Offset    string         `json:"offset"`
	Text      string         `json:"text"`
}

//flame:enum
type PreviewEndReason string

const (
	PreviewSettled   PreviewEndReason = "settled"
	PreviewDiscarded PreviewEndReason = "discarded"
)

type PreviewEnd struct {
	PreviewID string           `json:"previewId"`
	ItemID    string           `json:"itemId"`
	Reason    PreviewEndReason `json:"reason"`
}

type SessionEvent struct {
	Preview    *PreviewDelta `json:"preview,omitzero"`
	PreviewEnd *PreviewEnd   `json:"previewEnd,omitzero"`
	Change     *ViewChange   `json:"change,omitzero"`
	Reset      *SessionReset `json:"reset,omitzero"`
}
