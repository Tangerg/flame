package goals

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
)

type Workflow interface {
	GoalAuthor(context.Context) (author plugin.BindingChoice, selected bool, err error)
	DecideGoal(context.Context, plugin.BindingChoice, goalworkflow.Request) (goalworkflow.Decision, error)
}

func decideGoal(ctx context.Context, workflow Workflow, state goal.Snapshot, input goalworkflow.Request, incarnation goalref.IncarnationID, now time.Time) (goal.Goal, bool, error) {
	if (input.Signal == goalworkflow.Start || input.Signal == goalworkflow.Revise) && strings.TrimSpace(input.Objective) == "" {
		return goal.Goal{}, false, goal.ErrObjectiveRequired
	}
	if input.Signal != goalworkflow.Start {
		current := state.WorkflowValue()
		input.Current = &current
	}
	decision, err := workflow.DecideGoal(ctx, state.Author, input)
	if err != nil {
		return goal.Goal{}, false, err
	}
	if err := decisionError(decision); err != nil {
		return goal.Goal{}, false, err
	}
	if decision.Next == nil {
		return goal.Goal{}, false, nil
	}
	next, err := state.Publish(*decision.Next, incarnation, now)
	return next, true, err
}

func decisionError(d goalworkflow.Decision) error {
	if d.Refusal != "" && d.Next != nil {
		return errors.New("goals: contradictory workflow decision")
	}
	switch d.Refusal {
	case "":
		return nil
	case goalworkflow.NotResumable:
		return goal.ErrNotResumable
	case goalworkflow.BlockedReasonRequired:
		return goal.ErrBlockExplanationRequired
	default:
		return fmt.Errorf("%w: %q", ErrWorkflowRefused, d.Refusal)
	}
}

func transition(ctx context.Context, w Workflow, current goal.Goal, input goalworkflow.Request, incarnation goalref.IncarnationID, now time.Time) (goal.Goal, error) {
	next, changed, err := decideGoal(ctx, w, current.Snapshot(), input, incarnation, now)
	if err == nil && !changed {
		return goal.Goal{}, ErrWorkflowRefused
	}
	return next, err
}
