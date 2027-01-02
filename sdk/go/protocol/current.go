package protocol

import "time"

// Action is open, and its command repeats the condition so that it applies to the
// state the caller saw. Or it is closed for a reason.
type Action struct {
	Condition string `json:"condition,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func (a Action) Allowed() bool { return a.Condition != "" }

type Current struct {
	Start       Action        `json:"start"`
	Policy      EffectiveMode `json:"policy"`
	Plan        *Plan         `json:"plan,omitzero"`
	Goal        *Goal         `json:"goal,omitzero"`
	Maintenance *Maintenance  `json:"maintenance,omitzero"`
	Unresolved  []Effect      `json:"unresolved"`
}

type PlanRef struct {
	ID      string        `json:"id"`
	Version string        `json:"version"`
	Author  BindingChoice `json:"author"`
}

type TriggerRef struct {
	Source            Source `json:"source"`
	ProjectID         string `json:"projectId"`
	Event             string `json:"event"`
	OccurrenceID      string `json:"occurrenceId"`
	OccurrenceVersion string `json:"occurrenceVersion"`
}

type Run struct {
	// Ordinal is the position in local admission order, encoded in decimal.
	Ordinal          string         `json:"ordinal"`
	ID               string         `json:"id"`
	SessionID        string         `json:"sessionId"`
	HistoryID        string         `json:"historyId"`
	RootRunID        string         `json:"rootRunId"`
	ParentRunID      string         `json:"parentRunId,omitempty"`
	SpawnedByItemID  string         `json:"spawnedByItemId,omitempty"`
	TaskLabel        string         `json:"taskLabel,omitempty"`
	OpeningItemID    string         `json:"openingItemId,omitempty"`
	OpeningKeyDigest string         `json:"openingKeyDigest,omitempty"`
	GoalID           string         `json:"goalId,omitempty"`
	Compaction       *RunCompaction `json:"compaction,omitzero"`
	Background       *TriggerRef    `json:"background,omitzero"`
	Status           RunStatus      `json:"status"`
	Stopping         bool           `json:"stopping"`
	Recovering       bool           `json:"recovering"`
	CreatedAt        time.Time      `json:"createdAt"`
	FinishedAt       time.Time      `json:"finishedAt,omitzero"`
	Outcome          *Outcome       `json:"outcome,omitzero"`
	Model            SessionModel   `json:"model"`
	Usage            UsageSummary   `json:"usage"`
	ActiveMS         string         `json:"activeMs"`
	ContextTokens    string         `json:"contextTokens,omitempty"`
	Actions          RunActions     `json:"actions"`
}

type RunActions struct {
	Steer   Action `json:"steer"`
	Respond Action `json:"respond"`
	Cancel  Action `json:"cancel"`
}

//flame:enum
type MaintenanceState string

const (
	MaintenanceRestoring MaintenanceState = "restoring"
	MaintenanceCommitted MaintenanceState = "committed"
	MaintenanceFailed    MaintenanceState = "failed"
)

type Maintenance struct {
	ID             string           `json:"id"`
	SessionID      string           `json:"sessionId"`
	PriorHistoryID string           `json:"priorHistoryId"`
	HistoryID      string           `json:"historyId,omitempty"`
	State          MaintenanceState `json:"state"`
	Files          bool             `json:"files"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}

// Effect is an action that may have taken effect. Its ID names the tool Item,
// which holds the reason and everything else that is known about the action.
type Effect struct {
	ID             string    `json:"id"`
	Tool           ToolID    `json:"tool"`
	Title          string    `json:"title,omitempty"`
	Target         string    `json:"target,omitempty"`
	AcknowledgedAt time.Time `json:"acknowledgedAt,omitzero"`
}
