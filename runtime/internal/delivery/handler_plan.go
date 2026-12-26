package delivery

import (
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func planID(sessionID string) string {
	return identity.DigestStrings("plan", sessionID).String()
}

func presentPlanRef(sessionID string, value plan.Snapshot) protocol.PlanRef {
	id := planID(sessionID)
	return protocol.PlanRef{ID: id, Version: id + "." + strconv.FormatUint(value.Revision, 10), Author: presentChoice(value.Author)}
}

func presentPlan(sessionID string, value plan.Snapshot) *protocol.Plan {
	return &protocol.Plan{SessionID: sessionID, PlanRef: presentPlanRef(sessionID, value), Steps: presentPlanStepList(value.Steps), UpdatedAt: value.UpdatedAt}
}

func presentPlanStepList(steps []plan.Step) []protocol.PlanStep {
	presented := make([]protocol.PlanStep, 0, len(steps))
	for _, step := range steps {
		presented = append(presented, protocol.PlanStep{
			ID: step.ID, Description: step.Description, Status: presentPlanStatus(step.Status),
		})
	}
	return presented
}

func presentPlanStatus(status plan.Status) protocol.PlanStatus {
	switch status {
	case plan.StatusPending:
		return protocol.PlanStatusPending
	case plan.StatusInProgress:
		return protocol.PlanStatusInProgress
	case plan.StatusCompleted:
		return protocol.PlanStatusCompleted
	default:
		panic("delivery: unknown plan status")
	}
}
