package conversation

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func ClonePlan(plan *protocol.Plan) *protocol.Plan {
	if plan == nil {
		return nil
	}
	cloned := *plan
	cloned.Steps = slices.Clone(plan.Steps)
	return &cloned
}

func equalPlans(left, right *protocol.Plan) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.PlanRef == right.PlanRef && left.SessionID == right.SessionID && left.UpdatedAt.Equal(right.UpdatedAt) && slices.Equal(left.Steps, right.Steps)
}

func validatePlan(plan protocol.Plan) error {
	if plan.ID == "" || plan.Version == "" || plan.Author.InstallationID == "" || plan.UpdatedAt.IsZero() {
		return errors.New("plan has no committed version")
	}
	return nil
}
