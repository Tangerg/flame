package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type toolAdmission struct {
	call   preparedCall
	prompt *runs.ApprovalPrompt
	forced bool
}

func (o *observedInteractionTool) bindCall(arguments tool.Arguments, admission toolcontract.Admission) (preparedCall, error) {
	invocation, err := o.contract.Prepare(toolcontract.Request{Name: o.contract.Name(), Arguments: arguments.Canonical()}, admission)
	if rejection, rejected := toolcontract.ClassifyInputRejection(err); rejected {
		return refuseCall(arguments, "invalid effective arguments: "+rejection.Message()), nil
	}
	if err != nil {
		return preparedCall{}, fmt.Errorf("prepare the invocation: %w", err)
	}
	target, err := o.offer.Identity.Ref.ApprovalTarget(arguments)
	if err != nil {
		return refuseCall(arguments, "invalid effective arguments: "+run.Diagnostic(err)), nil
	}
	call := preparedCall{arguments: arguments, invocation: invocation, subject: target.Subject()}
	if names := target.ScriptTools(); names != nil {
		call.script, err = o.scriptTargets(names)
		if err != nil {
			return refuseCall(arguments, "invalid effective arguments: "+run.Diagnostic(err)), nil
		}
	}
	return call, nil
}

func (o *observedInteractionTool) admit(ctx context.Context, callID string, arguments tool.Arguments, admission toolcontract.Admission) (toolAdmission, error) {
	hook, err := o.hooks.beforeToolUse(ctx, toolHookInput{
		ExecutionScope: o.session.start.ExecutionScope, ToolName: o.contract.Name(), Arguments: arguments,
	})
	if err != nil {
		return toolAdmission{}, fmt.Errorf("run the hooks before it: %w", err)
	}
	if hook.arguments != nil {
		arguments = *hook.arguments
	}
	if hook.reason != "" {
		return toolAdmission{call: refuseCall(arguments, hook.reason)}, nil
	}
	call, err := o.bindCall(arguments, admission)
	if err != nil || call.failure != nil {
		return toolAdmission{call: call}, err
	}
	return o.authorize(ctx, callID, call, hook.requireApproval)
}

func (o *observedInteractionTool) authorize(ctx context.Context, callID string, call preparedCall, forced bool) (toolAdmission, error) {
	sessionID := o.session.start.SessionID
	input := approval.ToolCallInput{
		Tool: o.offer.Identity, Subject: call.subject, RequireApproval: forced,
		FileMutation: fileMutationScope(o.offer, call.arguments, o.session.start.Directory().Path()),
	}
	for _, target := range call.script {
		plan, err := o.authorizer.plan(ctx, sessionID, approval.ToolCallInput{Tool: target.offer.Identity, FileMutation: tool.FileMutationNone})
		if err != nil {
			return toolAdmission{}, fmt.Errorf("authorize script tool %q: %w", target.contract.Name(), err)
		}
		if plan.Action() == approval.GatePrompt {
			input.ScriptRequiresApproval = true
		}
	}
	plan, err := o.authorizer.authorize(ctx, sessionID, input, call.invocation)
	if err != nil {
		return toolAdmission{}, fmt.Errorf("authorize it: %w", err)
	}
	switch plan.Action() {
	case approval.GateDeny:
		return toolAdmission{call: refuseCall(call.arguments, approvalDenialMessage(plan.Denial(), o.contract.Name()))}, nil
	case approval.GatePass:
		// Passing a required approval means a saved rule approved this script.
		call.approved = forced || input.ScriptRequiresApproval
		return toolAdmission{call: call}, nil
	case approval.GatePrompt:
		definition := o.Definition()
		prompt := &runs.ApprovalPrompt{
			CallID: callID, Tool: o.offer.Identity, Name: definition.Name, Title: definition.Title,
			InputSchema: string(definition.InputSchema.JSON()), Arguments: call.arguments, Cause: plan.PromptCause(),
		}
		if err := prompt.Validate(); err != nil {
			return toolAdmission{}, err
		}
		return toolAdmission{call: call, prompt: prompt, forced: forced}, nil
	default:
		return toolAdmission{}, errors.New("execution: tool approval policy returned an unknown action")
	}
}
