package protocol

import "time"

//flame:enum
type UsageDimension string

const (
	UsageDay      UsageDimension = "day"
	UsageProvider UsageDimension = "provider"
	UsageModel    UsageDimension = "model"
	UsageOrigin   UsageDimension = "origin"
	UsageSession  UsageDimension = "session"
	UsageProject  UsageDimension = "project"
)

type UsageReportRequest struct {
	PageQuery
	SessionID string           `json:"sessionId,omitempty"`
	ProjectID string           `json:"projectId,omitempty"`
	RunID     string           `json:"runId,omitempty"`
	Provider  string           `json:"provider,omitempty"`
	Model     string           `json:"model,omitempty"`
	From      *time.Time       `json:"from,omitzero"`
	Until     *time.Time       `json:"until,omitzero"`
	Zone      string           `json:"zone,omitempty"`
	GroupBy   []UsageDimension `json:"groupBy,omitempty"`
}

type UsageCoverage struct {
	Possible  int `json:"possible"`
	Settled   int `json:"settled"`
	Failed    int `json:"failed"`
	Unknown   int `json:"unknown"`
	Reported  int `json:"reported"`
	Missing   int `json:"missing"`
	Priced    int `json:"priced"`
	Estimated int `json:"estimated"`
	Unpriced  int `json:"unpriced"`
}

type Money struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

//flame:enum
type UsageCompleteness string

const (
	UsageComplete UsageCompleteness = "complete"
	UsagePartial  UsageCompleteness = "partial"
	UsageUnknown  UsageCompleteness = "unknown"
)

type TokenUsage struct {
	Input        string            `json:"input,omitempty"`
	Output       string            `json:"output,omitempty"`
	CacheRead    string            `json:"cacheRead,omitempty"`
	CacheWrite   string            `json:"cacheWrite,omitempty"`
	Reasoning    string            `json:"reasoning,omitempty"`
	Cost         *Money            `json:"cost,omitzero"`
	Completeness UsageCompleteness `json:"completeness"`
}

type UsageBucket struct {
	Day       string        `json:"day,omitempty"`
	Provider  string        `json:"provider,omitempty"`
	Model     string        `json:"model,omitempty"`
	Origin    string        `json:"origin,omitempty"`
	SessionID string        `json:"sessionId,omitempty"`
	ProjectID string        `json:"projectId,omitempty"`
	CallCount int           `json:"callCount"`
	Tokens    TokenUsage    `json:"tokens"`
	Cost      []Money       `json:"cost"`
	Estimated []Money       `json:"estimated"`
	Coverage  UsageCoverage `json:"coverage"`
}

type UsageReport struct {
	Page[UsageBucket]
	From       *time.Time  `json:"from,omitzero"`
	Until      time.Time   `json:"until"`
	Zone       string      `json:"zone"`
	Totals     UsageBucket `json:"totals"`
	Sessions   int         `json:"sessions"`
	Runs       int         `json:"runs"`
	ObservedAt time.Time   `json:"observedAt"`
}
