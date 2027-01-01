package execution

import (
	"context"
	"errors"
	"fmt"
	"strings"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
	"github.com/samber/lo"
)

type interactionApprovalPolicy interface {
	Mode(ctx context.Context, sessionID identity.SessionID) (approval.Mode, error)
	Decide(ctx context.Context, query approval.Query) (approval.Decision, bool, error)
}

type ToolAuthorizer struct {
	policy   interactionApprovalPolicy
	reviewer *modeladapter.UtilityWriter
}

func NewToolAuthorizer(policy interactionApprovalPolicy, reviewer *modeladapter.UtilityWriter) (*ToolAuthorizer, error) {
	if lo.IsNil(policy) {
		return nil, errors.New("execution: tool approval policy is required")
	}
	if reviewer == nil {
		return nil, errors.New("execution: approval reviewer is required")
	}
	return &ToolAuthorizer{policy: policy, reviewer: reviewer}, nil
}

func (t *ToolAuthorizer) authorize(ctx context.Context, sessionID identity.SessionID, input approval.ToolCallInput, invocation toolcontract.Invocation) (approval.ToolCallPlan, error) {
	plan, err := t.plan(ctx, sessionID, input)
	if err != nil || plan.Action() != approval.GateReview {
		return plan, err
	}
	allowed := t.review(ctx, invocation)
	if err := context.Cause(ctx); err != nil {
		return approval.ToolCallPlan{}, err
	}
	// The mode and saved rules can change during inference.
	plan, err = t.plan(ctx, sessionID, input)
	if err != nil {
		return approval.ToolCallPlan{}, err
	}
	return plan.AfterReview(allowed), nil
}

func (t *ToolAuthorizer) plan(ctx context.Context, sessionID identity.SessionID, input approval.ToolCallInput) (approval.ToolCallPlan, error) {
	if err := input.Tool.Validate(); err != nil {
		return approval.ToolCallPlan{}, err
	}
	if err := sessionID.Validate(); err != nil {
		return approval.ToolCallPlan{}, err
	}
	if !input.FileMutation.Valid() {
		return approval.ToolCallPlan{}, fmt.Errorf("execution: tool authorization has invalid file mutation scope %q", input.FileMutation)
	}
	mode, err := t.policy.Mode(ctx, sessionID)
	if err != nil {
		return approval.ToolCallPlan{}, fmt.Errorf("execution: read tool approval mode: %w", err)
	}
	plan := input.Plan(mode)
	// A script declaration has no arguments. It asks only whether this
	// Tool needs a prompt. Each actual call still checks its own rules.
	if plan.Action() == approval.GateDeny || (input.Subject == "" && plan.Action() != approval.GatePrompt) {
		return plan, nil
	}
	decision, matched, err := t.policy.Decide(ctx, approval.Query{SessionID: sessionID, Tool: input.Tool, Subject: input.Subject})
	if err != nil {
		return approval.ToolCallPlan{}, fmt.Errorf("execution: evaluate remembered tool approval: %w", err)
	}
	if !matched {
		return plan, nil
	}
	return plan.ApplyRule(decision)
}

func fileMutationScope(
	executable toolcontract.Tool,
	arguments tool.Arguments,
	cwd string,
) tool.FileMutationScope {
	reporter, found := toolcontract.As[fs.MutationPathReporter](executable)
	if !found {
		return tool.FileMutationNone
	}
	paths, err := reporter.MutationPaths([]byte(arguments.Canonical()))
	if err != nil {
		return tool.FileMutationUnknown
	}
	if len(paths) == 0 {
		return tool.FileMutationNone
	}
	if strings.TrimSpace(cwd) == "" {
		return tool.FileMutationUnknown
	}
	for _, path := range paths {
		_, err := filesystem.ResolveInside(cwd, path)
		if errors.Is(err, filesystem.ErrOutside) {
			return tool.FileMutationOutsideWorkspace
		}
		if err != nil {
			return tool.FileMutationUnknown
		}
	}
	return tool.FileMutationWithinWorkspace
}

func approvalDenialMessage(denial approval.DenialCause, toolName string) string {
	switch denial {
	case approval.DenialPlanMode:
		return fmt.Sprintf("Plan mode is read-only, so %s is not allowed. Keep investigating with read-only tools, or ask for approval with exit_plan_mode.", toolName)
	case approval.DenialRememberedRule:
		return "Denied by an approval rule the user saved."
	default:
		return "Denied by the approval policy."
	}
}
