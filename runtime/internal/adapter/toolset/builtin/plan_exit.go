package builtin

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"

	"github.com/samber/lo"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

const exitDescription = "Ask the user to approve the plan and leave Plan mode.\n\n" +
	"Call it only after set_plan holds the complete proposed plan; the user reviews exactly that plan. " +
	"Approval leaves Plan mode so you can carry the plan out. Rejection keeps the session in Plan mode so you can revise the plan."

const unplannedExitDescription = "Ask the user to end Plan mode.\n\n" +
	"No plan can be recorded for approval in this session, so the user decides directly. First tell them what you intend to change. " +
	"If they agree, Plan mode ends and you can make the changes; otherwise the session stays read-only."

type exitArgs struct {
	Revision uint64 `json:"revision" jsonschema:"minimum=1" jsonschema_description:"The revision returned by the set_plan call that wrote the plan."`
}

type unplannedExitArgs struct{}

type exiter struct {
	modes planExitPolicy
	plan  planReviewer
}

func newExit(modes planExitPolicy, plan planReviewer) (toolcontract.Tool, error) {
	if lo.IsNil(modes) || lo.IsNil(plan) {
		return nil, fmt.Errorf("%s: Plan mode policy and Plan state are required", builtincontract.ExitPlanMode)
	}
	return newQuestionTool[exitArgs](
		toolcontract.FuncConfig{Name: string(builtincontract.ExitPlanMode), Description: exitDescription},
		&exiter{modes: modes, plan: plan},
	)
}

func (e *exiter) ask(ctx context.Context, args exitArgs) (transcript.Question, error) {
	sessionID := executionctx.SessionID(ctx)
	if err := requirePlanMode(ctx, e.modes, sessionID); err != nil {
		return transcript.Question{}, err
	}
	current, err := e.plan.State(ctx, sessionID)
	if err != nil {
		return transcript.Question{}, err
	}
	committed, authored := current.Authored()
	if !authored || len(committed.Document().Steps) == 0 {
		return transcript.Question{}, errors.New("the plan is empty; write it with set_plan first")
	}
	if committed.Revision() != args.Revision {
		return transcript.Question{}, fmt.Errorf("revision %d is not the current plan; pass the revision your last set_plan call returned", args.Revision)
	}
	prompt, err := e.plan.Review(ctx, committed.Document())
	if errors.Is(err, plugin.ErrUnavailable) {
		return transcript.Question{}, fmt.Errorf("the provider that wrote revision %d is unavailable; write the plan again with set_plan: %w", args.Revision, err)
	}
	if err != nil {
		return transcript.Question{}, err
	}
	return transcript.Question{Review: &plan.Review{Proposal: committed.Snapshot(), Prompt: prompt}}, nil
}

func (e *exiter) answered(ctx context.Context, question transcript.Question) (string, error) {
	decision := question.Review.Decision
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
	restored, changed, err := e.modes.ExitPlanMode(ctx, executionctx.SessionID(ctx), question.Review.Proposal.Revision)
	if err != nil {
		return "", err
	}
	if !changed {
		return "", pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: the plan or Plan mode changed before the approval took effect", builtincontract.ExitPlanMode))
	}
	return fmt.Sprintf("The user approved the plan and Plan mode is off; approval mode is %s again. Carry out the plan.", restored), nil
}

type unplannedExiter struct{ modes planExitPolicy }

func newUnplannedExit(modes planExitPolicy) (toolcontract.Tool, error) {
	if lo.IsNil(modes) {
		return nil, fmt.Errorf("%s: Plan mode policy is required", builtincontract.ExitPlanMode)
	}
	return newQuestionTool[unplannedExitArgs](
		toolcontract.FuncConfig{Name: string(builtincontract.ExitPlanMode), Description: unplannedExitDescription},
		&unplannedExiter{modes: modes},
	)
}

func (u *unplannedExiter) ask(ctx context.Context, _ unplannedExitArgs) (transcript.Question, error) {
	if err := requirePlanMode(ctx, u.modes, executionctx.SessionID(ctx)); err != nil {
		return transcript.Question{}, err
	}
	return transcript.Question{Fields: []transcript.QuestionField{{
		Header: "Plan mode", Prompt: "Leave Plan mode so the agent can make changes?", Kind: questioncontract.Choice,
		Options: []transcript.QuestionOption{
			{Label: "Leave Plan mode", Description: "Edits, commands and network access follow the approval mode again."},
			{Label: "Stay in Plan mode", Description: "The agent keeps read-only access."},
		},
	}}}, nil
}

func (u *unplannedExiter) answered(ctx context.Context, question transcript.Question) (string, error) {
	leave := question.Fields[0].Options[0].Label
	if !slices.Contains(question.Answers[0], leave) {
		return "The user did not agree to end Plan mode. The session stays read-only: keep investigating with read-only tools.", nil
	}
	restored, _, err := u.modes.LeavePlanMode(ctx, executionctx.SessionID(ctx))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Plan mode is off; approval mode is %s again. Make the changes.", restored), nil
}

func requirePlanMode(ctx context.Context, modes planExitPolicy, sessionID identity.SessionID) error {
	held, err := modes.InPlanMode(ctx, sessionID)
	if err == nil && !held {
		err = errors.New("the session is not in Plan mode")
	}
	return err
}
