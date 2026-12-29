package goal

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s Snapshot) WorkflowValue() goalworkflow.Value {
	status := goalworkflow.GoalStatus(s.Status)
	if s.Status == StatusComplete {
		status = goalworkflow.GoalCompleting
	}
	return goalworkflow.Value{Objective: s.Objective, Status: status, Reason: s.ReasonCode, Outcome: s.ReasonRunOutcome, Explanation: s.ReasonExplanation}
}

func (s Snapshot) Publish(value goalworkflow.Value, incarnation goalref.IncarnationID, now time.Time) (Goal, error) {
	if now.Before(s.UpdatedAt) {
		return Goal{}, errors.New("goal: decision predates captured state")
	}
	s.UpdatedAt = now

	s.Objective, s.Status, s.ReasonCode = value.Objective, Status(value.Status), value.Reason
	if value.Status == goalworkflow.GoalCompleting {
		s.Status = StatusComplete
	}
	s.ReasonRunOutcome, s.ReasonExplanation = value.Outcome, value.Explanation
	if s.Revision == 0 || incarnation != s.IncarnationID {
		s.IncarnationID, s.Revision, s.Used = incarnation, exactint.First().Value(), Usage{}
		s.CreatedAt = now
		s.CurrentRunID = identity.RunID{}
	} else {
		next, err := exactint.Restore(s.Revision)
		if err != nil {
			return Goal{}, err
		}
		next, err = next.Next()
		if err != nil {
			return Goal{}, err
		}
		s.Revision = next.Value()
	}
	return Restore(s)
}
