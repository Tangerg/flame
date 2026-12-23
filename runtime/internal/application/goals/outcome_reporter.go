package goals

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/sdk/go/goalworkflow"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/samber/lo"
)

type Outcome string

const (
	OutcomeCompleted Outcome = "completed"
	OutcomeBlocked   Outcome = "blocked"
)

func (Outcome) JSONSchemaEnum() []string {
	return []string{string(OutcomeCompleted), string(OutcomeBlocked)}
}

type ReportCommand struct {
	SessionID     identity.SessionID
	IncarnationID goalref.IncarnationID
	Outcome       Outcome
	Reason        string
}

var (
	ErrInvalidOutcome    = errors.New("goals: outcome must be completed or blocked")
	ErrOutcomeReason     = errors.New("goals: a completed outcome has no reason")
	ErrNoActiveGoal      = errors.New("goals: the session has no active goal")
	ErrOutcomeSuperseded = errors.New("goals: the reporting Run pursued a replaced goal")
)

// OutcomeReporter separates what the Goal's author decides from the write that
// makes it so: until Commit, a failed report has changed nothing.
type OutcomeReporter struct {
	workflow      Workflow
	goals         Store
	invalidations invalidation.Publish
	now           func() time.Time
}

func NewOutcomeReporter(store Store, workflow Workflow, invalidations invalidation.Publish) (*OutcomeReporter, error) {
	if lo.IsNil(store) || lo.IsNil(workflow) || invalidations == nil {
		return nil, errors.New("goals: outcome store, workflow and invalidations are required")
	}
	return &OutcomeReporter{workflow: workflow, goals: store, invalidations: invalidations, now: time.Now}, nil
}

func (o *OutcomeReporter) Decide(ctx context.Context, cmd ReportCommand) (goal.Replacement, error) {
	request := goalworkflow.Request{Signal: goalworkflow.Complete}
	switch reason := strings.TrimSpace(cmd.Reason); cmd.Outcome {
	case OutcomeCompleted:
		if reason != "" {
			return goal.Replacement{}, ErrOutcomeReason
		}
	case OutcomeBlocked:
		request = goalworkflow.Request{Signal: goalworkflow.Block, Explanation: reason}
	default:
		return goal.Replacement{}, ErrInvalidOutcome
	}
	current, found, err := loadGoal(ctx, o.goals, cmd.SessionID)
	if err != nil {
		return goal.Replacement{}, err
	}
	if !found || current.Status() != goal.StatusActive {
		return goal.Replacement{}, ErrNoActiveGoal
	}
	if cmd.IncarnationID != current.IncarnationID() {
		return goal.Replacement{}, ErrOutcomeSuperseded
	}
	next, err := transition(ctx, o.workflow, current, request, current.IncarnationID(), o.now())
	if err != nil {
		return goal.Replacement{}, err
	}
	return goal.NewReplacement(current.Version(), next)
}

func (o *OutcomeReporter) Commit(ctx context.Context, decided goal.Replacement) error {
	applied, err := o.goals.Save(ctx, decided)
	if err != nil {
		return err
	}
	if !applied {
		return goal.ErrStale
	}
	o.invalidations.Notify(invalidation.InSession(invalidation.Goals, decided.State().SessionID()))
	return nil
}
