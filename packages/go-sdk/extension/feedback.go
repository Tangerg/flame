package extension

import framevalue "github.com/Tangerg/frame/sdk/go/value"

type FeedbackDraft struct {
	Source    *ContributionSource `json:"source,omitempty"`
	SessionID string              `json:"sessionId,omitempty"`
	RunID     string              `json:"runId,omitempty"`
	ItemID    string              `json:"itemId,omitempty"`
	Payload   framevalue.JSON     `json:"payload"`
}
