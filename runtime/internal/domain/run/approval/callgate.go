package approval

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/destructive"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

type ToolCallInput struct {
	Tool                   tool.Identity
	RequireApproval        bool
	FileMutation           tool.FileMutationScope
	Subject                string
	ScriptRequiresApproval bool
}

type ToolCallPlan struct {
	action      GateAction
	denial      DenialCause
	promptCause PromptCause
}

func (t ToolCallPlan) Action() GateAction       { return t.action }
func (t ToolCallPlan) Denial() DenialCause      { return t.denial }
func (t ToolCallPlan) PromptCause() PromptCause { return t.promptCause }

type DenialCause string

const (
	DenialPlanMode       DenialCause = "planMode"
	DenialRememberedRule DenialCause = "rememberedRule"
)

type PromptCause string

const (
	PromptHook                PromptCause = "hook"
	PromptWorkspaceWrite      PromptCause = "workspaceWrite"
	PromptWorkspaceCommand    PromptCause = "workspaceCommand"
	PromptNetworkAccess       PromptCause = "networkAccess"
	PromptExternalTool        PromptCause = "externalTool"
	PromptOutsideWorkspace    PromptCause = "outsideWorkspace"
	PromptUnknownMutation     PromptCause = "unknownMutation"
	PromptCatastrophicCommand PromptCause = "catastrophicCommand"
	PromptScriptTools         PromptCause = "scriptTools"
)

type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

func (c PromptCause) Risk() RiskLevel {
	switch c {
	case PromptHook:
		return RiskLow
	case PromptWorkspaceWrite:
		return RiskMedium
	case PromptWorkspaceCommand, PromptNetworkAccess, PromptExternalTool, PromptOutsideWorkspace,
		PromptUnknownMutation, PromptCatastrophicCommand, PromptScriptTools:
		return RiskHigh
	default:
		return ""
	}
}

func (c PromptCause) Valid() bool { return c.Risk() != "" }

func (t ToolCallInput) Plan(mode Mode) ToolCallPlan {
	var command string
	if t.Tool.Ref.MatchField() == tool.MatchCommand {
		command = t.Subject
	}
	action := GateFor(t.Tool.Ref.SafetyClass(), mode, t.reviewable(command))
	if action == GateDeny {
		return ToolCallPlan{action: GateDeny, denial: DenialPlanMode}
	}
	if cause := t.escalation(command); cause != "" {
		return ToolCallPlan{action: GatePrompt, promptCause: cause}
	}
	if action == GatePass && !t.RequireApproval {
		return ToolCallPlan{action: GatePass}
	}
	if action == GateReview && !t.RequireApproval {
		return ToolCallPlan{action: GateReview, promptCause: t.promptCause()}
	}
	return ToolCallPlan{action: GatePrompt, promptCause: t.promptCause()}
}

// Script declarations lack the actual arguments. Only review concrete local calls.
func (t ToolCallInput) reviewable(command string) bool {
	switch t.Tool.Ref.SafetyClass() {
	case tool.SafetyClassWrite:
		return t.FileMutation == tool.FileMutationWithinWorkspace
	case tool.SafetyClassExec:
		return command != ""
	default:
		return false
	}
}

// These calls require confirmation even in an automatic mode. A script cannot
// pause mid-call, so it asks once on behalf of the tools it declares.
func (t ToolCallInput) escalation(command string) PromptCause {
	switch t.FileMutation {
	case tool.FileMutationNone, tool.FileMutationWithinWorkspace:
	case tool.FileMutationOutsideWorkspace:
		return PromptOutsideWorkspace
	default:
		return PromptUnknownMutation
	}
	if destructive.Command(command) {
		return PromptCatastrophicCommand
	}
	if t.ScriptRequiresApproval {
		return PromptScriptTools
	}
	return ""
}

func (t ToolCallInput) promptCause() PromptCause {
	switch t.Tool.Ref.SafetyClass() {
	case tool.SafetyClassSafe:
		return PromptHook
	case tool.SafetyClassWrite:
		return PromptWorkspaceWrite
	case tool.SafetyClassExec:
		if t.Tool.Ref.Source().Kind() == tool.BuiltInKind {
			return PromptWorkspaceCommand
		}
		return PromptExternalTool
	case tool.SafetyClassNetwork:
		return PromptNetworkAccess
	default:
		return ""
	}
}

// A fresh policy decision takes precedence over an in-flight review.
func (t ToolCallPlan) AfterReview(allowed bool) ToolCallPlan {
	if t.action != GateReview {
		return t
	}
	if allowed {
		return ToolCallPlan{action: GatePass}
	}
	t.action = GatePrompt
	return t
}

// A saved denial survives a switch to automatic approval. A saved allowance
// cannot reopen a call that the session's read-only stance has already refused.
func (t ToolCallPlan) ApplyRule(decision Decision) (ToolCallPlan, error) {
	if !decision.Valid() {
		return ToolCallPlan{}, fmt.Errorf("%w: unknown decision %q", ErrInvalidRule, decision)
	}
	switch t.action {
	case GateDeny:
		return t, nil
	case GatePass, GatePrompt, GateReview:
	default:
		return ToolCallPlan{}, fmt.Errorf("approval: unknown gate action %q", t.action)
	}
	if decision == Deny {
		return ToolCallPlan{action: GateDeny, denial: DenialRememberedRule}, nil
	}
	return ToolCallPlan{action: GatePass}, nil
}
