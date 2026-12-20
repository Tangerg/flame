package goal

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (state Snapshot) WorkflowValue() goalworkflow.Value {
	status := goalworkflow.GoalStatus(state.Status)
	if state.Status == StatusComplete {
		status = goalworkflow.GoalCompleting
	}
	return goalworkflow.Value{Objective: state.Objective, Status: status, Reason: state.ReasonCode, Outcome: state.ReasonRunOutcome, Explanation: state.ReasonExplanation}
}

func (state Snapshot) Publish(value goalworkflow.Value, author extension.ContributionSource, incarnation goalref.IncarnationID, now time.Time) (Goal, error) {
	if state.Author != (extension.ContributionSource{}) && state.Author != author {
		return Goal{}, errors.New("goal: author differs from captured incarnation")
	}
	if err := author.Validate(); err != nil {
		return Goal{}, err
	}
	state.Author = author
	if now.Before(state.UpdatedAt) {
		return Goal{}, errors.New("goal: decision predates captured state")
	}
	state.UpdatedAt = now

	state.Objective, state.Status, state.ReasonCode = value.Objective, Status(value.Status), value.Reason
	if value.Status == goalworkflow.GoalCompleting {
		state.Status = StatusComplete
	}
	state.ReasonRunOutcome, state.ReasonExplanation = value.Outcome, value.Explanation
	if state.Revision == 0 || incarnation != state.IncarnationID {
		state.IncarnationID, state.Revision, state.Used = incarnation, exactint.First().Value(), Usage{}
		state.CreatedAt = now
		state.CurrentRunID = identity.RunID{}
	} else {
		next, err := exactint.Restore(state.Revision)
		if err != nil {
			return Goal{}, err
		}
		next, err = next.Next()
		if err != nil {
			return Goal{}, err
		}
		state.Revision = next.Value()
	}
	return Restore(state)
}
