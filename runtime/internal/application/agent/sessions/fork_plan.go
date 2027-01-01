package sessions

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ForkPlan struct {
	parentWorkspace session.Workspace
	basis           HistoryBasis
	origin          ForkOrigin
	material        ForkMaterial
	planReplacement *plan.Replacement
}

func (m ForkMaterial) ValidateChild() error {
	if m.Session.ParentID().IsZero() || m.Session.Revision() != exactint.First().Value() {
		return errors.New("sessions: fork requires a new child session")
	}
	if err := m.validateHistory(); err != nil {
		return fmt.Errorf("sessions: fork plan snapshot: %w", err)
	}
	roots := make(map[identity.RunID]struct{}, len(m.Runs))
	for _, value := range m.Runs {
		if value.Lineage().IsRoot() {
			roots[value.ID()] = struct{}{}
		}
	}
	for _, capture := range m.PlanBoundaries {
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

func (f ForkPlan) ParentID() identity.SessionID { return f.material.Session.ParentID() }

func (f ForkPlan) ParentMatches(parent Info) bool {
	basis, err := parent.HistoryBasis()
	return err == nil && parent.Session.Workspace() == f.parentWorkspace && basis == f.basis
}

func (f ForkPlan) Origin() ForkOrigin { return f.origin }

// Material borrows the rekeyed history and its plan boundaries for the write.
func (f ForkPlan) Material() ForkMaterial { return f.material }

func (f ForkPlan) PlanReplacement() *plan.Replacement { return f.planReplacement }
