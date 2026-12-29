package protocol

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

//flame:enum
type ModelCallKind string

const (
	ModelCallChat      ModelCallKind = "chat"
	ModelCallEmbedding ModelCallKind = "embedding"
)

//flame:enum
type ModelCallState string

const (
	ModelCallStarted   ModelCallState = "started"
	ModelCallCompleted ModelCallState = "completed"
	ModelCallFailed    ModelCallState = "failed"
	ModelCallUnknown   ModelCallState = "unknown"
)

// ModelUse names whose work a model call does.
//
//flame:enum
type ModelUse string

const (
	ModelUseInteraction ModelUse = ModelUse(flamemodel.Interaction)
	ModelUseUtility     ModelUse = ModelUse(flamemodel.Utility)
	ModelUseIndependent ModelUse = ModelUse(flamemodel.Independent)
)

// CallOrigin names who asked for the work.
//
//flame:enum
type CallOrigin string

const (
	CallOriginHuman     CallOrigin = CallOrigin(extension.Human)
	CallOriginModel     CallOrigin = CallOrigin(extension.Model)
	CallOriginAutomatic CallOrigin = CallOrigin(extension.Automatic)
)

type GetModelCallRequest struct {
	SessionKey
	CallID string `json:"callId"`
}

// ModelCall is one request to a model.
type ModelCall struct {
	SessionKey
	ID        string        `json:"id"`
	RunID     string        `json:"runId,omitempty"`
	Kind      ModelCallKind `json:"kind"`
	Use       ModelUse      `json:"use"`
	Origin    CallOrigin    `json:"origin"`
	Requested SessionModel  `json:"requested"`
	// Served is the model that the provider says answered.
	Served        string         `json:"served,omitempty"`
	State         ModelCallState `json:"state"`
	StartedAt     time.Time      `json:"startedAt"`
	EndedAt       time.Time      `json:"endedAt,omitzero"`
	FirstOutputMS *int64         `json:"firstOutputMs,omitzero"`
	Tokens        *TokenUsage    `json:"tokens,omitzero"`
	Cost          *Money         `json:"cost,omitzero"`
	Failure       string         `json:"failure,omitempty"`
	Request       *Content       `json:"request,omitzero"`
	Response      *Content       `json:"response,omitzero"`
}
