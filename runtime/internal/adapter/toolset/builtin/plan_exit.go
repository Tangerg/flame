package builtin

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
	"github.com/samber/lo"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

const (
	approveLabel = "Approve"
	rejectLabel  = "Reject"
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

func newExit(modes planExitPolicy, plan planStateReader, interrupt runs.InterruptFunc) (toolcontract.Tool, error) {
	if lo.IsNil(modes) || lo.IsNil(plan) {
		return nil, fmt.Errorf("%s: Plan mode policy and Plan state are required", builtincontract.ExitPlanMode)
	}
	e := &exiter{modes: modes, plan: plan}
	return newInterruptTool[exitArgs](
		toolcontract.FuncConfig{Name: string(builtincontract.ExitPlanMode), Description: exitDescription},
		interrupt,
		e.request,
		e.render,
	)
}

func (e *exiter) request(ctx context.Context, args exitArgs) (runs.Interrupt, error) {
	sessionID := executionctx.SessionID(ctx)
	if sessionID.IsZero() {
		return nil, fmt.Errorf("%s: no active session", builtincontract.ExitPlanMode)
	}
	mode, err := e.modes.Mode(ctx, sessionID)
	if err != nil {
		return nil, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.ExitPlanMode, err))
	}
	if mode != approval.ModePlan {
		return nil, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: the session is not in Plan mode", builtincontract.ExitPlanMode))
	}
	state, err := e.plan.State(ctx, sessionID)
	if err != nil {
		return nil, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.ExitPlanMode, err))
	}
	steps := state.Steps()
	if len(steps) == 0 {
		return nil, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: the plan is empty; write it with set_plan first", builtincontract.ExitPlanMode))
	}

	committed, ok := state.State()
	if !ok || committed.Revision() != args.Revision {
		return nil, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: revision %d is not the current plan; pass the revision your last set_plan call returned", builtincontract.ExitPlanMode, args.Revision))
	}
	prompt, err := e.plan.Review(ctx, committed)
	if err != nil {
		return nil, pluginsdk.DefiniteToolFailure(err)
	}
	arguments := fmt.Sprintf(`{"revision":%d}`, args.Revision)
	pending := runs.QuestionPrompt{
		ToolName:  string(builtincontract.ExitPlanMode),
		Arguments: arguments,
		Fields: []transcript.QuestionField{{
			Prompt: prompt,
			Header: "Plan",
			Kind:   questioncontract.Choice,
			Options: []transcript.QuestionOption{
				{Label: approveLabel, Description: "Approve this Plan and allow execution"},
				{Label: rejectLabel, Description: "Keep Plan mode and revise the Plan"},
			},
		}},
	}
	if validateErr := pending.Validate(); validateErr != nil {
		return nil, fmt.Errorf("%s: %w", builtincontract.ExitPlanMode, validateErr)
	}
	return pending, nil
}

func (e *exiter) render(ctx context.Context, args exitArgs, resolution run.InterruptResolution) (string, error) {
	if selectedChoice(resolution.Question().Answers()) != approveLabel {
		return "The user rejected the plan. The session stays in Plan mode: revise the plan with set_plan or keep investigating.", nil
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
	return fmt.Sprintf("The user approved the plan and Plan mode is off; approval mode is %s again. Carry out the plan.", modeName(restored)), nil
}

func selectedChoice(answers [][]string) string {
	if len(answers) == 0 || len(answers[0]) == 0 {
		return ""
	}
	return answers[0][0]
}

func modeName(mode approval.Mode) string {
	switch mode {
	case approval.ModeSafe:
		return "safe"
	case approval.ModeBalanced:
		return "balanced"
	case approval.ModeYolo:
		return "yolo"
	default:
		return "unknown"
	}
}
