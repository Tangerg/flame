package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

type toolAdmission struct {
	call   preparedCall
	prompt *runs.ApprovalPrompt
	forced bool
}

func (o *observedInteractionTool) authorizationRequest(callID string, arguments tool.Arguments) ToolAuthorizationRequest {
	definition := o.Definition()
	return ToolAuthorizationRequest{
		SessionID: o.start.SessionID, WorkspaceCWD: o.start.WorkspaceCWD,
		CallID: callID, Tool: o.ref, Title: definition.Title, QualifiedName: definition.Name != o.ref.ModelName(),
		SourceFingerprint: o.sourceFingerprint, InputSchema: string(o.binding.Contract().Definition().InputSchema.JSON()), Arguments: arguments,
		SafetyClass:  o.interpreter.SafetyClass(o.ref),
		FileMutation: fileMutationScope(o.inner, arguments, o.start.CWD),
		ShellCommand: o.interpreter.ShellCommand(o.ref, arguments.Canonical()),
	}
}

func (o *observedInteractionTool) bindCall(arguments tool.Arguments, admission toolcontract.Admission) (preparedCall, error) {
	contract := o.binding.Contract()
	invocation, err := contract.Prepare(toolcontract.Request{Name: contract.Name(), Arguments: arguments.Canonical()}, admission)
	if err != nil {
		if rejection, ok := toolcontract.ClassifyInputRejection(err); ok {
			return refuseCall(arguments, "invalid effective arguments: "+rejection.Message())
		}
		return preparedCall{}, hostFailure(fmt.Errorf("execution: prepare Tool %q invocation: %w", contract.Name(), err))
	}
	return preparedCall{arguments: arguments, invocation: invocation}, nil
}

func (o *observedInteractionTool) admit(ctx context.Context, callID string, arguments tool.Arguments, admission toolcontract.Admission) (toolAdmission, error) {
	hook, err := o.hooks.BeforeToolUse(ctx, InteractionToolHookInput{
		SessionID: o.start.SessionID, CWD: o.start.CWD, WorkspaceCWD: o.start.WorkspaceCWD,
		ToolName: o.binding.Contract().Name(), Arguments: arguments,
	})
	if err != nil {
		return toolAdmission{}, hostFailure(fmt.Errorf("execution: run pre-Tool hook: %w", err))
	}
	if hook.arguments != nil {
		arguments = *hook.arguments
	}
	if hook.reason != "" {
		return deniedAdmission(arguments, hook.reason)
	}
	call, err := o.bindCall(arguments, admission)
	if err != nil || call.failure != nil {
		return toolAdmission{call: call}, err
	}
	request := o.authorizationRequest(callID, arguments)
	request.RequireApproval = hook.requireApproval
	decision, err := o.authorize(ctx, &request)
	if err != nil {
		if errors.Is(err, tool.ErrInvalidArguments) {
			return deniedAdmission(arguments, "invalid effective arguments: "+run.Diagnostic(err))
		}
		return toolAdmission{}, hostFailure(fmt.Errorf("execution: authorize Tool %q: %w", o.binding.Contract().Name(), err))
	}
	if decision.reason != "" {
		return deniedAdmission(arguments, decision.reason)
	}
	if decision.approval != nil {
		if err := validateToolApprovalPrompt(request, *decision.approval); err != nil {
			return toolAdmission{}, hostFailure(err)
		}
		return toolAdmission{call: call, prompt: decision.approval, forced: request.RequireApproval}, nil
	}
	// Passing a required approval means a remembered rule approved this script.
	call.approved = request.RequireApproval || request.ScriptRequiresApproval
	return toolAdmission{call: call}, nil
}

func deniedAdmission(arguments tool.Arguments, reason string) (toolAdmission, error) {
	call, err := refuseCall(arguments, reason)
	return toolAdmission{call: call}, err
}

func (o *observedInteractionTool) authorize(ctx context.Context, request *ToolAuthorizationRequest) (ToolAuthorizationDecision, error) {
	if o.scriptCatalog != nil {
		required, err := o.scriptRequiresApproval(ctx, request.Arguments)
		if err != nil {
			return ToolAuthorizationDecision{}, err
		}
		request.ScriptRequiresApproval = required
	}
	if !o.interpreter.UsesStandardPolicy(o.ref) {
		if request.RequireApproval {
			return denyTool("a lifecycle hook requires approval, but approval is unavailable"), nil
		}
		return allowTool(), nil
	}
	return o.authorizer.AuthorizeTool(ctx, *request)
}
