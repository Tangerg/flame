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

//flame:enum
type AttemptState string

const (
	AttemptReserved  AttemptState = "reserved"
	AttemptSent      AttemptState = "sent"
	AttemptSucceeded AttemptState = "succeeded"
	AttemptFailed    AttemptState = "failed"
	AttemptUnknown   AttemptState = "unknown"
	AttemptNotSent   AttemptState = "notSent"
)

//flame:enum
type Pricing string

const (
	PriceReported  Pricing = "reported"
	PriceBilled    Pricing = "billed"
	PriceEstimated Pricing = "estimated"
)

type Attempt struct {
	ID            string            `json:"id"`
	CallID        string            `json:"callId"`
	Index         int               `json:"index"`
	Kind          ModelEndpointKind `json:"kind"`
	Actual        SessionModel      `json:"actual"`
	Caller        Actor             `json:"caller"`
	Endpoint      string            `json:"endpoint"`
	State         AttemptState      `json:"state"`
	StartedAt     time.Time         `json:"startedAt"`
	SentAt        time.Time         `json:"sentAt,omitzero"`
	EndedAt       time.Time         `json:"endedAt,omitzero"`
	FirstOutputMS *int64            `json:"firstOutputMs,omitzero"`
	Usage         *TokenUsage       `json:"usage,omitzero"`
	Pricing       Pricing           `json:"pricing,omitzero"`
	Request       *Content          `json:"request,omitzero"`
	Response      *Content          `json:"response,omitzero"`
	Problem       *FailureData      `json:"problem,omitzero"`
}
type Invocation struct {
	SessionKey
	ID            string               `json:"id"`
	RunID         string               `json:"runId"`
	ItemID        string               `json:"itemId,omitempty"`
	Origin        string               `json:"origin"`
	Requested     SessionModel         `json:"requested"`
	StartedAt     time.Time            `json:"startedAt"`
	EndedAt       time.Time            `json:"endedAt,omitzero"`
	State         ModelInvocationState `json:"state"`
	FirstOutputMS *int64               `json:"firstOutputMs,omitzero"`
	Usage         *TokenUsage          `json:"usage,omitzero"`
	ObservedText  string               `json:"observedText,omitempty"`
	Problem       *FailureData         `json:"problem,omitzero"`
}
type ListInvocationsRequest struct {
	SessionKey
	RunID string `json:"runId"`
	PageQuery
}
