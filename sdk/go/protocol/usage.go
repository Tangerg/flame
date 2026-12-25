package protocol

import "time"

//flame:enum
type UsageDimension string

const (
	UsageDay      UsageDimension = "day"
	UsageProvider UsageDimension = "provider"
	UsageModel    UsageDimension = "model"
	UsageUse      UsageDimension = "use"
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

// Money is an estimate from a provider's list prices. No provider reports a bill.
type Money struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

// TokenUsage counts tokens. One model call leaves out what its provider does not
// report.
type TokenUsage struct {
	Input      string `json:"input"`
	Output     string `json:"output"`
	CacheRead  string `json:"cacheRead,omitempty"`
	CacheWrite string `json:"cacheWrite,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
}

// UsageSummary adds up a set of model calls. Its tokens and its cost cover only
// the calls that Reported and Priced count.
type UsageSummary struct {
	Calls     int64       `json:"calls"`
	Completed int64       `json:"completed"`
	Failed    int64       `json:"failed"`
	Unknown   int64       `json:"unknown"`
	Reported  int64       `json:"reported"`
	Priced    int64       `json:"priced"`
	Tokens    *TokenUsage `json:"tokens,omitzero"`
	Cost      *Money      `json:"cost,omitzero"`
}

type UsageBucket struct {
	Day       string   `json:"day,omitempty"`
	Provider  string   `json:"provider,omitempty"`
	Model     string   `json:"model,omitempty"`
	Use       ModelUse `json:"use,omitempty"`
	SessionID string   `json:"sessionId,omitempty"`
	ProjectID string   `json:"projectId,omitempty"`
	UsageSummary
}

type UsageReport struct {
	Page[UsageBucket]
	From       *time.Time   `json:"from,omitzero"`
	Until      time.Time    `json:"until"`
	Zone       string       `json:"zone"`
	Totals     UsageSummary `json:"totals"`
	Sessions   int          `json:"sessions"`
	Runs       int          `json:"runs"`
	ObservedAt time.Time    `json:"observedAt"`
}
