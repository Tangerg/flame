package protocol

import "time"

type ListAttemptsRequest struct {
	CallID string `json:"callId"`
	PageQuery
}

//flame:enum
type ModelEndpointKind string

const (
	ModelEndpointChat      ModelEndpointKind = "chat"
	ModelEndpointEmbedding ModelEndpointKind = "embedding"
)

//flame:enum
type ModelInvocationState string

const (
	ModelInvocationStarted   ModelInvocationState = "started"
	ModelInvocationCompleted ModelInvocationState = "completed"
	ModelInvocationFailed    ModelInvocationState = "failed"
	ModelInvocationUnknown   ModelInvocationState = "unknown"
)

type Attempt struct {
	ID        string               `json:"id"`
	CallID    string               `json:"callId"`
	Kind      ModelEndpointKind    `json:"kind"`
	Actual    SessionModel         `json:"actual"`
	Caller    Actor                `json:"caller"`
	State     ModelInvocationState `json:"state"`
	StartedAt time.Time            `json:"startedAt"`
	EndedAt   time.Time            `json:"endedAt,omitzero"`
	Usage     *TokenUsage          `json:"usage,omitzero"`
	Request   *Content             `json:"request,omitzero"`
	Response  *Content             `json:"response,omitzero"`
}
type Invocation struct {
	SessionKey
	ID            string               `json:"id"`
	RunID         string               `json:"runId"`
	Origin        string               `json:"origin"`
	Requested     SessionModel         `json:"requested"`
	StartedAt     time.Time            `json:"startedAt"`
	EndedAt       time.Time            `json:"endedAt,omitzero"`
	State         ModelInvocationState `json:"state"`
	FirstOutputMS *int64               `json:"firstOutputMs,omitzero"`
	Usage         *TokenUsage          `json:"usage,omitzero"`
	ObservedText  string               `json:"observedText,omitempty"`
}
type ListInvocationsRequest struct {
	SessionKey
	RunID string `json:"runId"`
	PageQuery
}
