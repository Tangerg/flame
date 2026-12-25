package protocol

import "time"

type Action struct {
	Allowed   bool       `json:"allowed"`
	Condition *Condition `json:"condition,omitzero"`
	Reason    string     `json:"reason,omitempty"`
}

type Condition struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
}

type Current struct {
	Active      *Run          `json:"active,omitzero"`
	Latest      *Run          `json:"latest,omitzero"`
	Start       Action        `json:"start"`
	Policy      EffectiveMode `json:"policy"`
	Plan        *PlanRef      `json:"plan,omitzero"`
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
	ID              string       `json:"id"`
	SessionID       string       `json:"sessionId"`
	HistoryID       string       `json:"historyId"`
	RootRunID       string       `json:"rootRunId"`
	ParentRunID     string       `json:"parentRunId,omitempty"`
	SpawnedByItemID string       `json:"spawnedByItemId,omitempty"`
	TaskLabel       string       `json:"taskLabel,omitempty"`
	OpeningItemID   string       `json:"openingItemId,omitempty"`
	GoalID          string       `json:"goalId,omitempty"`
	Background      *TriggerRef  `json:"background,omitzero"`
	Status          RunStatus    `json:"status"`
	Stopping        bool         `json:"stopping"`
	Recovering      bool         `json:"recovering"`
	CreatedAt       time.Time    `json:"createdAt"`
	FinishedAt      time.Time    `json:"finishedAt,omitzero"`
	Outcome         *Outcome     `json:"outcome,omitzero"`
	Model           SessionModel `json:"model"`
	Actions         RunActions   `json:"actions"`
}

type RunActions struct {
	Steer   Action `json:"steer"`
	Respond Action `json:"respond"`
	Cancel  Action `json:"cancel"`
}

//flame:enum
type MaintenanceState string

const (
	MaintenancePrepared            MaintenanceState = "prepared"
	MaintenanceRestoring           MaintenanceState = "restoring"
	MaintenanceCommitted           MaintenanceState = "committed"
	MaintenanceFailed              MaintenanceState = "failed"
	MaintenanceNeedsReconciliation MaintenanceState = "needsReconciliation"
)

type Maintenance struct {
	ID             string           `json:"id"`
	SessionID      string           `json:"sessionId"`
	PriorHistoryID string           `json:"priorHistoryId"`
	HistoryID      string           `json:"historyId,omitempty"`
	State          MaintenanceState `json:"state"`
	Effects        []Effect         `json:"effects"`
	Problem        *FailureData     `json:"problem,omitzero"`
}

//flame:enum
type EffectState string

const (
	EffectPrepared   EffectState = "prepared"
	EffectDispatched EffectState = "dispatched"
	EffectConfirmed  EffectState = "confirmed"
	EffectFailed     EffectState = "failed"
	EffectUnknown    EffectState = "unknown"
)

type Effect struct {
	ID             string       `json:"id"`
	Kind           string       `json:"kind"`
	Title          string       `json:"title,omitempty"`
	Target         string       `json:"target,omitempty"`
	State          EffectState  `json:"state"`
	Subject        *Ref         `json:"subject,omitzero"`
	UpdatedAt      time.Time    `json:"updatedAt"`
	AcknowledgedAt time.Time    `json:"acknowledgedAt,omitzero"`
	Problem        *FailureData `json:"problem,omitzero"`
}
