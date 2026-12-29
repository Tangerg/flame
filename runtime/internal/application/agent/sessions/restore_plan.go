package sessions

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
)

type RestorePlan struct {
	basis              HistoryBasis
	favorite           bool
	sessionReplacement session.Replacement
	history            HistorySnapshot
	planReplacement    *plan.Replacement
	retirement         *ResourceRetirement
}

func newRestorePlan(
	snapshot Snapshot, basis HistoryBasis,
	sessionReplacement session.Replacement,
	planReplacement *plan.Replacement,
) (RestorePlan, error) {
	if err := sessionReplacement.Validate(); err != nil {
		return RestorePlan{}, fmt.Errorf("sessions: restore plan session replacement: %w", err)
	}
	owned, err := ownHistory(snapshot.HistorySnapshot)
	if err != nil {
		return RestorePlan{}, fmt.Errorf("sessions: restore plan snapshot: %w", err)
	}
	restoredSession := sessionReplacement.State()
	if owned.Session.ID() != restoredSession.ID() {
		return RestorePlan{}, errors.New("sessions: restore plan session replacement has a different identity")
	}
	replacement, err := ownRestorePlanReplacement(snapshot.Plan, planReplacement)
	if err != nil {
		return RestorePlan{}, err
	}
	owned.Session = restoredSession
	var retirement *ResourceRetirement
	if _, replacing := sessionReplacement.Expected(); replacing {
		value, err := newResourceRetirement(restoredSession.ID())
		if err != nil {
			return RestorePlan{}, err
		}
		retirement = &value
	}
	return RestorePlan{
		basis: basis, favorite: snapshot.Favorite,
		sessionReplacement: sessionReplacement,
		history:            owned,
		planReplacement:    replacement,
		retirement:         retirement,
	}, nil
}

func (r RestorePlan) Retirement() (ResourceRetirement, bool) {
	if r.retirement == nil {
		return ResourceRetirement{}, false
	}
	return *r.retirement, true
}

func ownRestorePlanReplacement(document plan.Document, replacement *plan.Replacement) (*plan.Replacement, error) {
	if err := validateRestorePlanReplacement(document, replacement); err != nil {
		return nil, err
	}
	if replacement == nil {
		return nil, nil
	}
	owned := *replacement
	return &owned, nil
}

func validateRestorePlanReplacement(document plan.Document, replacement *plan.Replacement) error {
	if replacement == nil {
		if document.Authored() {
			return errors.New("sessions: restore plan has a document without a plan replacement")
		}
		return nil
	}
	if err := replacement.Validate(); err != nil {
		return fmt.Errorf("sessions: restore plan: plan replacement: %w", err)
	}
	if !replacement.State().Document().Equal(document) {
		return errors.New("sessions: restore plan: plan replacement differs from the restored document")
	}
	return nil
}

func (r RestorePlan) SessionReplacement() session.Replacement { return r.sessionReplacement }

func (r RestorePlan) History() HistorySnapshot { return r.history.clone() }

func (r RestorePlan) PlanReplacement() *plan.Replacement {
	clonedPlanReplacement := r.planReplacement
	if clonedPlanReplacement != nil {
		clonedPlanReplacement = new(*clonedPlanReplacement)
	}
	return clonedPlanReplacement
}

func (r RestorePlan) Basis() HistoryBasis { return r.basis }
func (r RestorePlan) Favorite() bool      { return r.favorite }
