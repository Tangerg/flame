package builtin

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	"github.com/samber/lo"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

const exitDescription = "Ask the user to approve the plan and leave Plan mode.\n\n" +
	"Call it only after set_plan holds the complete proposed plan; the user reviews exactly that plan. " +
	"Approval leaves Plan mode so you can carry the plan out. Rejection keeps the session in Plan mode so you can revise the plan."

type exitArgs struct {
	Revision uint64 `json:"revision" jsonschema:"minimum=1" jsonschema_description:"The revision returned by the set_plan call that wrote the plan."`
}

type exiter struct {
	modes planExitPolicy
	plan  planStateReader
}

func newExit(modes planExitPolicy, plan planStateReader) (toolcontract.Tool, error) {
	if lo.IsNil(modes) || lo.IsNil(plan) {
		return nil, fmt.Errorf("%s: Plan mode policy and Plan state are required", builtincontract.ExitPlanMode)
	}
	e := &exiter{modes: modes, plan: plan}
	return newQuestionTool(
		toolcontract.FuncConfig{Name: string(builtincontract.ExitPlanMode), Description: exitDescription},
		e.request,
	)
}

func (e *exiter) request(ctx context.Context, args exitArgs) (questionPlan, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return questionPlan{}, fmt.Errorf("%s: no active session", builtincontract.ExitPlanMode)
	}
	mode, err := e.modes.Mode(ctx, sessionID)
	if err != nil {
		return questionPlan{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.ExitPlanMode, err))
	}
	if mode != approval.ModePlan {
		return questionPlan{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: the session is not in Plan mode", builtincontract.ExitPlanMode))
	}
	state, err := e.plan.State(ctx, sessionID)
	if err != nil {
		return questionPlan{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.ExitPlanMode, err))
	}
	steps := state.Steps()
	if len(steps) == 0 {
		return questionPlan{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: the plan is empty; write it with set_plan first", builtincontract.ExitPlanMode))
	}

	committed, ok := state.State()
	if !ok || committed.Revision() != args.Revision {
		return questionPlan{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: revision %d is not the current plan; pass the revision your last set_plan call returned", builtincontract.ExitPlanMode, args.Revision))
	}
	prompt, err := e.plan.Review(ctx, committed)
	if err != nil {
		return questionPlan{}, pluginsdk.DefiniteToolFailure(err)
	}
	return questionPlan{
		question: transcript.Question{Review: &plan.Review{Proposal: committed.Snapshot(), Prompt: prompt}},
		answer: func(answer run.QuestionAnswer) (string, error) {
			return e.render(ctx, args, answer.Review())
		},
	}, nil
}

func (e *exiter) render(ctx context.Context, args exitArgs, decision *plan.Decision) (string, error) {
	if decision.Verdict != plan.Approve {
		outcome := "The user rejected the plan."
		if decision.Verdict == plan.RequestChanges {
			outcome = "The user requested changes to the plan."
		}
		if decision.Reason != "" {
			outcome += " Reason: " + decision.Reason
		}
		return outcome + " The session stays in Plan mode: revise the plan with set_plan or keep investigating.", nil
	}
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return "", fmt.Errorf("%s: no active session", builtincontract.ExitPlanMode)
	}
	restored, changed, err := e.modes.ExitPlanMode(ctx, sessionID, args.Revision)
	if err != nil {
		return "", err
	}
	if !changed {
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: the plan or Plan mode changed before the approval took effect", builtincontract.ExitPlanMode))
	}
	return fmt.Sprintf("The user approved the plan and Plan mode is off; approval mode is %s again. Carry out the plan.", restored), nil
}
