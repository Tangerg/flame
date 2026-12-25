package schedule

import "time"

// Listing is a definition together with what became of its firings.
type Listing struct {
	Snapshot
	LatestRun StartedRun `json:"latestRun,omitzero"`
	// LatestRefusal is present while no later firing has started a Run.
	LatestRefusal RefusedRun `json:"latestRefusal,omitzero"`
}

type StartedRun struct {
	RunReference
	FiredAt time.Time `json:"firedAt"`
}

type RefusedRun struct {
	Code    string    `json:"code"`
	Message string    `json:"message,omitempty"`
	FiredAt time.Time `json:"firedAt"`
}
