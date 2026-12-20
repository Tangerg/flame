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

type ViewChange struct {
	Previous     string          `json:"previous"`
	Cursor       string          `json:"cursor"`
	Info         *SessionInfo    `json:"info,omitzero"`
	Items        []Item          `json:"items,omitempty"`
	InvalidItems []string        `json:"invalidItems,omitempty"`
	Inputs       *Page[Delivery] `json:"inputs,omitzero"`
	Requests     *Page[Request]  `json:"requests,omitzero"`
	Invalidate   []string        `json:"invalidate,omitempty"`
}

type SessionReset struct {
	Reason    string `json:"reason"`
	CanReload bool   `json:"canReload"`
}

type PreviewDelta struct {
	PreviewID string `json:"previewId"`
	RunID     string `json:"runId"`
	ItemID    string `json:"itemId"`
	Block     int    `json:"block"`
	Channel   string `json:"channel"`
	Offset    string `json:"offset"`
	Text      string `json:"text"`
}

type PreviewEnd struct {
	PreviewID string `json:"previewId"`
	ItemID    string `json:"itemId"`
	Reason    string `json:"reason"`
}

type SessionEvent struct {
	Preview    *PreviewDelta `json:"preview,omitzero"`
	PreviewEnd *PreviewEnd   `json:"previewEnd,omitzero"`
	Change     *ViewChange   `json:"change,omitzero"`
	Reset      *SessionReset `json:"reset,omitzero"`
}
