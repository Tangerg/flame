package protocol

type WatchSessionRequest struct {
	GetSessionSnapshotRequest
	Previews *bool `json:"previews,omitzero"`
}

// ViewChange has every record that is new or has changed since the last event of
// the watch. Info and Requests are complete. A history only grows until it is
// replaced, which ends the watch, so a change never takes a record away.
// Each list has the same order as in SessionView. A revision keeps its
// position, even when the change omits unchanged neighbors.
type ViewChange struct {
	Info     SessionInfo   `json:"info"`
	Items    []Item        `json:"items,omitempty"`
	Runs     []Run         `json:"runs,omitempty"`
	Inputs   []InputRecord `json:"inputs,omitempty"`
	Requests []Request     `json:"requests"`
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
