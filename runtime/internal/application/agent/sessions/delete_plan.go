package sessions

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type DeletePlan struct {
	retirement ResourceRetirement
}

func NewDeletePlan(sessionID identity.SessionID) (DeletePlan, error) {
	retirement, err := newResourceRetirement(sessionID)
	if err != nil {
		return DeletePlan{}, fmt.Errorf("sessions: delete plan: %w", err)
	}
	return DeletePlan{retirement: retirement}, nil
}

func (d DeletePlan) SessionID() identity.SessionID { return d.retirement.SessionID() }

func (d DeletePlan) Retirement() ResourceRetirement { return d.retirement }

var ErrMaintenancePending = errors.New("sessions: history maintenance is pending")

type DeleteTarget struct {
	SessionID    identity.SessionID
	HistoryID    string
	Version      string
	LatestRootID identity.RunID
}

type Removal struct {
	ID        identity.SessionID
	RemovedAt time.Time
}

func (target DeleteTarget) check(entry Info) error {
	if entry.Session.ID() != target.SessionID || entry.HistoryID != target.HistoryID {
		return ErrHistoryChanged
	}
	if entry.Maintenance != nil {
		return ErrMaintenancePending
	}
	if entry.ActiveRoot != nil || entry.Goal != nil {
		return run.ErrSessionBusy
	}
	if len(entry.Unresolved) > 0 {
		return ErrUnresolvedHistory
	}
	var latest identity.RunID
	if entry.LastRoot != nil {
		latest = entry.LastRoot.ID()
	}
	if latest != target.LatestRootID || entry.Version() != target.Version {
		return session.ErrRevisionConflict
	}
	return nil
}
