package sessions

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
)

type PlanServices struct {
	Boundaries   planBoundaries
	Replacements *PlanCoordinator
}

func (c *Coordinator) boundaryPlanReplacement(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) (*plan.Replacement, error) {
	if runID.IsZero() {
		return c.recordedPlanReplacement(ctx, sessionID, plan.Document{})
	}
	document, found, err := c.plan.Boundaries.Boundary(ctx, runID)
	if err != nil || !found {
		return nil, err
	}
	return c.recordedPlanReplacement(ctx, sessionID, document)
}

func (c *Coordinator) recordedPlanReplacement(ctx context.Context, sessionID identity.SessionID, document plan.Document) (*plan.Replacement, error) {
	current, err := c.plan.Replacements.State(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return c.plan.Replacements.recorded(current, document)
}
