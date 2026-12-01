package protocol

import "github.com/Tangerg/flame/packages/go-sdk/extension"

type FeedbackRequest struct {
	Source    *extension.ContributionSource `json:"source,omitempty"`
	SessionID string                        `json:"sessionId,omitempty"`
	RunID     string                        `json:"runId,omitempty"`
	ItemID    string                        `json:"itemId,omitempty"`
	Payload   string                        `json:"payload"`
}
