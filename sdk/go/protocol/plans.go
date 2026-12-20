package protocol

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/planworkflow"
)

type Plan struct {
	PlanRef
	SessionID string     `json:"sessionId"`
	Steps     []PlanStep `json:"steps"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type GetPlanRequest struct {
	SessionKey
	Version string `json:"version,omitempty"`
}

type PlanStep struct {
	ID          string     `json:"id"`
	Description string     `json:"description"`
	Status      PlanStatus `json:"status"`
}

//flame:enum
type PlanStatus string

const (
	PlanStatusPending    PlanStatus = PlanStatus(planworkflow.PlanStatusPending)
	PlanStatusInProgress PlanStatus = PlanStatus(planworkflow.PlanStatusInProgress)
	PlanStatusCompleted  PlanStatus = PlanStatus(planworkflow.PlanStatusCompleted)
)
