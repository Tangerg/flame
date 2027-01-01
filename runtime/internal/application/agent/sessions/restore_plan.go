package sessions

import (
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
	history := snapshot.HistorySnapshot
	history.Session = sessionReplacement.State()
	var retirement *ResourceRetirement
	if _, replacing := sessionReplacement.Expected(); replacing {
		value, err := newResourceRetirement(history.Session.ID())
		if err != nil {
			return RestorePlan{}, err
		}
		retirement = &value
	}
	return RestorePlan{
		basis: basis, favorite: snapshot.Favorite,
		sessionReplacement: sessionReplacement,
		history:            history,
		planReplacement:    planReplacement,
		retirement:         retirement,
	}, nil
}

func (r RestorePlan) Retirement() (ResourceRetirement, bool) {
	if r.retirement == nil {
		return ResourceRetirement{}, false
	}
	return *r.retirement, true
}

func (r RestorePlan) SessionReplacement() session.Replacement { return r.sessionReplacement }

// History borrows the checked snapshot for the duration of the restore.
func (r RestorePlan) History() HistorySnapshot { return r.history }

func (r RestorePlan) PlanReplacement() *plan.Replacement { return r.planReplacement }

func (r RestorePlan) Basis() HistoryBasis { return r.basis }
func (r RestorePlan) Favorite() bool      { return r.favorite }
