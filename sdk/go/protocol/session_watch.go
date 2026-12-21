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
	ResetGap            ResetReason = "gap"
	ResetExpired        ResetReason = "expired"
	ResetRestarted      ResetReason = "restarted"
	ResetHistoryChanged ResetReason = "historyChanged"
	ResetAccessChanged  ResetReason = "accessChanged"
	ResetDeleted        ResetReason = "deleted"
	ResetTooLarge       ResetReason = "tooLarge"
)

type SessionReset struct {
	Reason    ResetReason `json:"reason"`
	CanReload bool        `json:"canReload"`
}

//flame:enum
type PreviewChannel string

const (
	PreviewText    PreviewChannel = "text"
	PreviewSummary PreviewChannel = "summary"
	PreviewStdout  PreviewChannel = "stdout"
	PreviewStderr  PreviewChannel = "stderr"
)

type PreviewDelta struct {
	PreviewID string         `json:"previewId"`
	RunID     string         `json:"runId"`
	ItemID    string         `json:"itemId"`
	Block     int            `json:"block"`
	Channel   PreviewChannel `json:"channel"`
	Offset    string         `json:"offset"`
	Text      string         `json:"text"`
}

//flame:enum
type PreviewEndReason string

const (
	PreviewSettled   PreviewEndReason = "settled"
	PreviewDiscarded PreviewEndReason = "discarded"
	PreviewReplaced  PreviewEndReason = "replaced"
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
