package protocol

import "time"

func (s Session) Key() SessionKey { return SessionKey{SessionID: s.ID, HistoryID: s.HistoryID} }

func (r Run) Key() SessionKey { return SessionKey{SessionID: r.SessionID, HistoryID: r.HistoryID} }

type SessionKey struct {
	SessionID string `json:"sessionId"`
	HistoryID string `json:"historyId"`
}

//flame:enum
type InputDisposition string

const (
	InputPending    InputDisposition = "pending"
	InputApplied    InputDisposition = "applied"
	InputNotApplied InputDisposition = "notApplied"
)

//flame:enum
type InputObservation string

const (
	ObservationIncluded    InputObservation = "included"
	ObservationPending     InputObservation = "pending"
	ObservationUnknown     InputObservation = "unknown"
	ObservationNotIncluded InputObservation = "notIncluded"
)

//flame:enum
type DeliveryOrigin string

const (
	DeliveryOpening  DeliveryOrigin = "opening"
	DeliveryResponse DeliveryOrigin = "response"
	DeliverySteer    DeliveryOrigin = "steer"
)

type Delivery struct {
	UserItemID  string           `json:"userItemId"`
	RootRunID   string           `json:"rootRunId"`
	Origin      DeliveryOrigin   `json:"origin"`
	Sequence    string           `json:"sequence"`
	AcceptedAt  time.Time        `json:"acceptedAt"`
	Disposition InputDisposition `json:"disposition"`
	Reason      string           `json:"reason,omitempty"`
	ResolvedAt  time.Time        `json:"resolvedAt,omitzero"`
	Observation InputObservation `json:"observation"`
}

type InputRecord struct {
	Delivery Delivery `json:"delivery"`
	Blocks   []Block  `json:"blocks"`
}

type GetInputRequest struct {
	SessionKey
	UserItemID string `json:"userItemId"`
}

type ListInputsRequest struct {
	SessionKey
	PageQuery
	RootRunID   string           `json:"rootRunId,omitempty"`
	Disposition InputDisposition `json:"disposition,omitempty"`
}
