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
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

const createDescription = "Start an autonomous Goal that keeps working on an objective across many turns until it is done.\n\n" +
	"Use this only when the user explicitly asks for work to continue on its own, such as \"keep going until all tests pass\". For an ordinary request, do the work now and track it with set_plan instead. " +
	"The Goal starts after this turn ends and keeps starting new turns until it reports an outcome or the user stops it. Put the user's desired end state in objective."

const getDescription = "Get this session's autonomous Goal with its objective, status, stop reason, usage and timestamps.\n\n" +
	"Returns goal=null when the session has no Goal. Check it before create_goal when you are not sure whether one exists."

var reportDescription = fmt.Sprintf("Report that the autonomous Goal you are working on is finished or blocked.\n\n"+
	"Report `%s` only when the whole objective is achieved and verified. Report `%s` only when progress needs the user's input or an outside change, and give a concrete reason. "+
	"Do not report a plan, a partial result or an intention as completion, and do not report just because this turn is ending: until an outcome is reported, the Goal continues in a new turn automatically.",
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
	Report(ctx context.Context, command goals.ReportCommand) (goals.ReportResult, error)
}

type goalStarter interface {
	Start(context.Context, goals.StartCommand, operation.Reply[goal.Goal]) error
}

type creator struct{ goals goalStarter }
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
func NewCreate(starter goalStarter) (toolcontract.Tool, error) {
	if lo.IsNil(starter) {
		return nil, fmt.Errorf("%s: Goal starter is required", builtincontract.CreateGoal)
	}
	return toolcontract.NewFunc[createArgs, goalResult](
		toolcontract.FuncConfig{Name: string(builtincontract.CreateGoal), Description: createDescription},
		(&creator{goals: starter}).create,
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
		return goalResult{Message: "No active session; a Goal must belong to a session."}, nil
	}
	if strings.TrimSpace(args.Objective) == "" {
		return goalResult{Message: "Provide a non-empty autonomous objective."}, nil
	}
	capabilities := executionctx.RunCapabilities(ctx)
	// Nobody chose a model for this Goal, so its Runs follow the Session's
	// selection rather than a copy of the model this Run happens to use.
	var g goal.Goal
	err := c.goals.Start(ctx, goals.StartCommand{
		SessionID: sessionID, Objective: args.Objective, Capabilities: capabilities,
	}, operation.DirectReply(&g))
	if err != nil {
		switch {
		case errors.Is(err, goals.ErrGoalActive):
			return goalResult{Message: "An active Goal already exists for this session. Inspect it with get_goal before deciding what to do."}, nil
		case errors.Is(err, goals.ErrNoSession):
			return goalResult{Message: "The current session no longer exists; no Goal was created."}, nil
		case errors.Is(err, goals.ErrClosed):
			return goalResult{Message: "The service is shutting down; no Goal was created."}, nil
		case errors.Is(err, goals.ErrGoalConflict):
			return goalResult{Message: "The Goal changed concurrently. Inspect the current state with get_goal before retrying."}, nil
		default:
			return goalResult{}, err
		}
	}
	view := viewOf(g)
	return goalResult{
		Goal:    &view,
		Message: "Goal created. Its autonomous loop will begin after the current Run releases the session.",
	}, nil
}

func (g *getter) get(ctx context.Context, _ getArgs) (goalResult, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return goalResult{Message: "No active session; there is no session Goal to inspect."}, nil
	}
	current, ok, err := g.goals.Current(ctx, sessionID)
	if err != nil {
		return goalResult{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.GetGoal, err))
	}
	if !ok {
		return goalResult{Message: "No Goal exists for this session."}, nil
	}
	view := viewOf(current)
	return goalResult{Goal: &view}, nil
}

func (o *outcomeReporter) report(ctx context.Context, args reportArgs) (string, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return "No active session; cannot report a Goal outcome.", nil
	}
	incarnationID, goalRun := executionctx.GoalIncarnationID(ctx)
	if !goalRun {
		return "This Run is not pursuing a Goal; no outcome was reported.", nil
	}
	reason := ""
	if args.Reason != nil {
		reason = *args.Reason
	}
	result, err := o.goals.Report(ctx, goals.ReportCommand{
		SessionID:     sessionID,
		IncarnationID: incarnationID,
		Outcome:       args.Outcome,
		Reason:        reason,
	})
	if err != nil {
		return "", err
	}
	switch result {
	case goals.ReportApplied:
		if args.Outcome == goals.OutcomeCompleted {
			return "Goal outcome reported as completed. The autonomous loop will stop after this Run.", nil
		}
		return "Goal outcome reported as blocked. The loop will stop and surface the reason to the user.", nil
	case goals.ReportNoActiveGoal:
		return "No active Goal exists for this session; no outcome was reported.", nil
	case goals.ReportSuperseded:
		return "This Run belongs to a superseded Goal; no outcome was reported.", nil
	case goals.ReportConflict:
		return "The Goal changed concurrently; inspect it with get_goal before reporting an outcome.", nil
	case goals.ReportReasonRequired:
		return "Provide a concrete reason when reporting a blocked Goal.", nil
	case goals.ReportReasonForbidden:
		return "Omit reason when reporting a completed Goal.", nil
	case goals.ReportInvalidOutcome:
		return "Invalid Goal outcome; use completed or blocked.", nil
	default:
		return "", errors.New("goal tool report result has no presentation")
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
	case goalworkflow.GoalReasonRuntimeRestarted:
		return "the service restarted; resume to continue"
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
