package delivery

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) GetPlan(ctx context.Context, in protocol.GetPlanRequest) (*protocol.Plan, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	var revision uint64
	if in.Version != "" {
		number, ok := strings.CutPrefix(in.Version, planID(in.SessionID)+".")
		revision, err = strconv.ParseUint(number, 10, 53)
		if !ok || err != nil || revision == 0 || strconv.FormatUint(revision, 10) != number {
			return nil, protocol.ErrPlanUnavailable
		}
	}
	current, err := s.queries.PlanState(ctx, sessionID, in.HistoryID, revision)
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return nil, protocol.ErrHistoryChanged
	}
	if err != nil {
		return nil, wireSessionErr(err)
	}
	state, authored := current.Authored()
	if !authored {
		if in.Version != "" {
			return nil, protocol.ErrPlanUnavailable
		}
		return nil, nil
	}
	return presentPlan(in.SessionID, state.Snapshot()), nil
}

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
