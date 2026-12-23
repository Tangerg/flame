package builtin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

const createDescription = "Start an autonomous goal that keeps working on an objective over many turns until it is done.\n\n" +
	"Use it only when the user explicitly asks for work to continue on its own, such as \"keep going until all tests pass\"; for an ordinary request, do the work now and track it with set_plan. " +
	"The goal starts after this turn ends and keeps starting new turns until it reports an outcome or the user stops it."

const getDescription = "Get this session's goal: its objective, status, stop reason, usage and timestamps.\n\n" +
	"Returns goal=null when there is none. Check it before create_goal when you are not sure one exists."

var reportDescription = fmt.Sprintf("Report that the goal you are working on is completed or blocked.\n\n"+
	"Report `%s` only when the whole objective is achieved and verified. Report `%s` only when progress needs the user's input or an outside change, and say what. "+
	"Do not report a plan, a partial result or an intention as completed, or report just because this turn is ending: until an outcome is reported, the goal continues in a new turn.",
	goals.OutcomeCompleted, goals.OutcomeBlocked)

type createArgs struct {
	Objective string `json:"objective" jsonschema:"required,minLength=1" jsonschema_description:"The complete end state to reach, in the user's words where possible."`
}

type getArgs struct{}

type reportArgs struct {
	Outcome goals.Outcome `json:"outcome" jsonschema:"required" jsonschema_description:"Whether the objective is completed or blocked."`
	Reason  *string       `json:"reason,omitzero" jsonschema_description:"What blocks progress and what must change. Required for blocked; omit for completed."`
}

type GoalReader interface {
	Current(ctx context.Context, sessionID identity.SessionID) (goal.Goal, bool, error)
}

type GoalOutcomeReporter interface {
	Decide(ctx context.Context, command goals.ReportCommand) (goal.Replacement, error)
	Commit(ctx context.Context, decided goal.Replacement) error
}

type goalStarter interface {
	Slot(context.Context, identity.SessionID) (goal.Slot, error)
	Start(context.Context, goals.StartCommand, operation.Reply[goal.Goal]) error
}

type creator struct {
	goals    goalStarter
	transact func(context.Context, func(context.Context) error) error
}
type getter struct{ goals GoalReader }
type outcomeReporter struct{ goals GoalOutcomeReporter }

type goalResult struct {
	Goal    *goalView `json:"goal" jsonschema:"nullable"`
	Message string    `json:"message,omitempty"`
}

type goalView struct {
	SessionID       string      `json:"session_id"`
	Objective       string      `json:"objective"`
	Status          goal.Status `json:"status"`
	Reason          string      `json:"reason,omitempty"`
	Provider        string      `json:"provider,omitempty"`
	Model           string      `json:"model,omitempty"`
	ReasoningEffort string      `json:"reasoning_effort,omitempty"`

	Usage     usageView `json:"usage"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type usageView struct {
	Runs    int      `json:"runs"`
	CostUSD *float64 `json:"cost_usd,omitzero"`
	Steps   int      `json:"steps"`
}

// Assembled after the Goal Driver because starting a Goal consumes the later-built
// Run coordinator.
func NewCreate(starter goalStarter, transact func(context.Context, func(context.Context) error) error) (toolcontract.Tool, error) {
	if lo.IsNil(starter) {
		return nil, fmt.Errorf("%s: Goal starter is required", builtincontract.CreateGoal)
	}
	if transact == nil {
		return nil, fmt.Errorf("%s: transactor is required", builtincontract.CreateGoal)
	}
	return toolcontract.NewFunc[createArgs, goalResult](
		toolcontract.FuncConfig{Name: string(builtincontract.CreateGoal), Description: createDescription},
		(&creator{goals: starter, transact: transact}).create,
	)
}

func NewGet(reader GoalReader) (toolcontract.Tool, error) {
	if lo.IsNil(reader) {
		return nil, fmt.Errorf("%s: Goal reader is required", builtincontract.GetGoal)
	}
	return toolcontract.NewFunc[getArgs, goalResult](
		toolcontract.FuncConfig{Name: string(builtincontract.GetGoal), Description: getDescription},
		(&getter{goals: reader}).get,
	)
}

func NewReport(reporter GoalOutcomeReporter) (toolcontract.Tool, error) {
	if lo.IsNil(reporter) {
		return nil, fmt.Errorf("%s: Goal outcome reporter is required", builtincontract.ReportGoalOutcome)
	}
	return toolcontract.NewFunc[reportArgs, string](
		toolcontract.FuncConfig{Name: string(builtincontract.ReportGoalOutcome), Description: reportDescription},
		(&outcomeReporter{goals: reporter}).report,
	)
}

func (c *creator) create(ctx context.Context, args createArgs) (goalResult, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return goalResult{Message: "There is no active session to start a goal in."}, nil
	}
	if strings.TrimSpace(args.Objective) == "" {
		return goalResult{Message: "The objective is empty. Describe the end state to reach."}, nil
	}
	slot, err := c.goals.Slot(ctx, sessionID)
	var created goal.Goal
	committing := false
	if err == nil {
		// Nobody chose a model for this Goal, so its Runs follow the Session's
		// selection rather than a copy of the model this Run happens to use.
		err = c.goals.Start(ctx, goals.StartCommand{HistoryID: slot.HistoryID, SlotVersion: slot.Tag(),
			SessionID: sessionID, Objective: args.Objective, Capabilities: executionctx.RunCapabilities(ctx),
		}, func(ctx context.Context, write func(context.Context) (goal.Goal, error)) error {
			committing = true
			return c.transact(ctx, func(tx context.Context) (err error) {
				created, err = write(tx)
				return err
			})
		})
	}
	switch {
	case err == nil:
		view := viewOf(created)
		return goalResult{Goal: &view, Message: "Goal created. It starts working after this turn ends."}, nil
	case errors.Is(err, goals.ErrGoalExists):
		return goalResult{Message: "This session already has a goal. Check it with get_goal."}, nil
	case errors.Is(err, goals.ErrNoSession):
		return goalResult{Message: "The session no longer exists, so no goal was created."}, nil
	case errors.Is(err, goals.ErrClosed):
		return goalResult{Message: "Flame is shutting down, so no goal was created."}, nil
	case errors.Is(err, project.ErrArchived):
		return goalResult{Message: "The project is archived, so no goal was created."}, nil
	case errors.Is(err, goal.ErrStale):
		return goalResult{Message: "The goal changed at the same time. Check it with get_goal before trying again."}, nil
	case !committing:
		return goalResult{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.CreateGoal, err))
	default:
		return goalResult{}, err
	}
}

func (g *getter) get(ctx context.Context, _ getArgs) (goalResult, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return goalResult{Message: "There is no active session, so there is no goal."}, nil
	}
	current, ok, err := g.goals.Current(ctx, sessionID)
	if err != nil {
		return goalResult{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.GetGoal, err))
	}
	if !ok {
		return goalResult{Message: "This session has no goal."}, nil
	}
	view := viewOf(current)
	return goalResult{Goal: &view}, nil
}

func (o *outcomeReporter) report(ctx context.Context, args reportArgs) (string, error) {
	incarnationID, goalRun := executionctx.GoalIncarnationID(ctx)
	if !goalRun {
		return "This turn is not working on a goal, so no outcome was reported.", nil
	}
	decided, err := o.goals.Decide(ctx, goals.ReportCommand{
		SessionID:     executionctx.SessionID(ctx),
		IncarnationID: incarnationID,
		Outcome:       args.Outcome,
		Reason:        lo.FromPtr(args.Reason),
	})
	switch {
	case err == nil:
	case errors.Is(err, goals.ErrNoActiveGoal):
		return "This session has no active goal, so no outcome was reported.", nil
	case errors.Is(err, goals.ErrOutcomeSuperseded):
		return "This turn belongs to a goal that was replaced, so no outcome was reported.", nil
	case errors.Is(err, goal.ErrBlockExplanationRequired):
		return "Give a reason when reporting blocked.", nil
	case errors.Is(err, goals.ErrOutcomeReason):
		return "Omit reason when reporting completed.", nil
	default:
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.ReportGoalOutcome, err))
	}
	switch err := o.goals.Commit(ctx, decided); {
	case errors.Is(err, goal.ErrStale):
		return "The goal changed at the same time. Check it with get_goal before reporting again.", nil
	case err != nil:
		return "", err
	case args.Outcome == goals.OutcomeCompleted:
		return "Reported the goal as completed. It stops after this turn.", nil
	default:
		return "Reported the goal as blocked. It stops after this turn and shows the user your reason.", nil
	}
}

func viewOf(g goal.Goal) goalView {
	selection, used := g.ModelSelection(), g.Used()
	return goalView{
		SessionID:       g.SessionID().String(),
		Objective:       g.Objective(),
		Status:          g.Status(),
		Reason:          reasonText(g.Reason()),
		Provider:        selection.Provider(),
		Model:           selection.Model(),
		ReasoningEffort: selection.ReasoningEffort(),
		Usage: usageView{
			Runs:    used.Runs,
			CostUSD: used.Cost.OptionalUSD(),
			Steps:   used.Steps,
		},
		CreatedAt: g.CreatedAt(),
		UpdatedAt: g.UpdatedAt(),
	}
}

func reasonText(reason goal.Reason) string {
	switch reason.Code() {
	case "":
		return ""
	case goalworkflow.GoalReasonStoppedByUser:
		return "stopped by the user"
	case goalworkflow.GoalReasonPursuitInterrupted:
		return "the service was interrupted while pursuing it; resume to continue"
	case goalworkflow.GoalReasonRunStartFailed:
		return "could not start the next Run"
	case goalworkflow.GoalReasonAwaitingInput:
		return "the Run is waiting for user input"
	case goalworkflow.GoalReasonTerminalOutcomeMissing:
		return "the Run ended without a terminal outcome"
	case goalworkflow.GoalReasonRunNotCompleted:
		outcome, _ := reason.RunOutcome()
		return "the Run ended: " + string(outcome)
	case goalworkflow.GoalReasonBlockedByModel:
		explanation, _ := reason.Explanation()
		return explanation
	default:
		return "the Goal stopped"
	}
}
