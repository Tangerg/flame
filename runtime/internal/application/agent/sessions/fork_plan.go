package sessions

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ForkPlan struct {
	parentID        identity.SessionID
	parentWorkspace session.Workspace
	basis           HistoryBasis
	origin          ForkOrigin
	history         HistorySnapshot
	planBoundaries  []RunPlanBoundary
	planReplacement *plan.Replacement
}

func newForkPlan(
	parent session.Session,
	basis HistoryBasis,
	material ForkMaterial,
	origin ForkOrigin,
	planReplacement *plan.Replacement,
) (ForkPlan, error) {
	parentID := parent.ID()
	if err := parentID.Validate(); err != nil {
		return ForkPlan{}, fmt.Errorf("sessions: fork plan parent: %w", err)
	}
	history := material.HistorySnapshot
	if err := history.validateHistory(); err != nil {
		return ForkPlan{}, fmt.Errorf("sessions: fork plan snapshot: %w", err)
	}
	if history.Session.ParentID() != parentID {
		return ForkPlan{}, errors.New("sessions: fork plan child belongs to a different parent")
	}
	if history.Session.Revision() != exactint.First().Value() {
		return ForkPlan{}, errors.New("sessions: fork plan child is not at its initial revision")
	}
	if err := validateForkPlanBoundaries(history.Runs, material.PlanBoundaries); err != nil {
		return ForkPlan{}, err
	}
	if planReplacement != nil {
		if err := planReplacement.Validate(); err != nil {
			return ForkPlan{}, fmt.Errorf("sessions: fork plan replacement: %w", err)
		}
		if !planReplacement.ExpectedVersion().IsUnwritten() {
			return ForkPlan{}, errors.New("sessions: fork plan replacement does not start from an unwritten plan")
		}
		planReplacement = new(*planReplacement)
	}
	return ForkPlan{
		parentID: parentID, parentWorkspace: parent.Workspace(), basis: basis, origin: origin,
		history: history, planBoundaries: material.PlanBoundaries, planReplacement: planReplacement,
	}, nil
}

func validateForkPlanBoundaries(runs []HistoryRun, captures []RunPlanBoundary) error {
	roots := make(map[identity.RunID]struct{}, len(runs))
	for _, value := range runs {
		if value.Lineage().IsRoot() {
			roots[value.ID()] = struct{}{}
		}
	}
	for _, capture := range captures {
		if _, matched := roots[capture.RunID]; !matched {
			return fmt.Errorf("sessions: fork plan capture refers to a missing or repeated root run %q", capture.RunID)
		}
		if err := capture.Document.Validate(); err != nil {
			return fmt.Errorf("sessions: fork plan capture for run %q: %w", capture.RunID, err)
		}
		delete(roots, capture.RunID)
	}
	return nil
}

func (f ForkPlan) ParentID() identity.SessionID { return f.parentID }

func (f ForkPlan) ParentMatches(parent Info) bool {
	basis, err := parent.HistoryBasis()
	return err == nil && parent.Session.Workspace() == f.parentWorkspace && basis == f.basis
}

func (f ForkPlan) Origin() ForkOrigin { return f.origin }

func (f ForkPlan) History() HistorySnapshot { return f.history.clone() }

func (f ForkPlan) PlanBoundaries() []RunPlanBoundary {
	owned := slices.Clone(f.planBoundaries)
	for i := range owned {
		owned[i].Document = owned[i].Document.Clone()
	}
	return owned
}

func (f ForkPlan) PlanReplacement() *plan.Replacement {
	if f.planReplacement == nil {
		return nil
	}
	return new(*f.planReplacement)
}
