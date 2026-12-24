package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	corechat "github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type preparedCall struct {
	invocation toolcontract.Invocation
	arguments  tool.Arguments
	failure    error
	input      *toolcontract.InputRequest
	// approved reports that the user approved the call, by answering its prompt
	// or through a remembered rule, rather than the policy passing it.
	approved bool
}

func refuseCall(arguments tool.Arguments, reason string) preparedCall {
	return preparedCall{arguments: arguments, failure: refused(reason)}
}

// prepare returns the call to run, the input it needs first, or the decision
// that refuses it. An error is a fault that kept the call from being decided.
func (o *observedInteractionTool) prepare(ctx context.Context, bound toolcontract.Invocation, call toolDispatch) (preparedCall, error) {
	callID, arguments := call.id.String(), call.proposed
	admission := toolcontract.Admission{IdempotencyKey: bound.IdempotencyKey()}
	if continued, ok := bound.Continuation(); ok {
		return o.resumePreparedTool(callID, continued, admission)
	}
	if len(o.session.toolProposals) > 0 {
		proposed, err := o.proposedArguments(ctx, callID, arguments)
		if err != nil {
			return preparedCall{}, fmt.Errorf("prepare its arguments: %w", err)
		}
		arguments = proposed
	}
	admitted, err := o.admit(ctx, callID, arguments, admission)
	if err != nil || admitted.prompt == nil {
		return admitted.call, err
	}
	if !slices.Contains(o.start.InterruptTypes, run.InterruptApproval) {
		return refuseCall(admitted.call.arguments, "approval input is unavailable for this Run"), nil
	}
	input, err := runinput.Request(ctx, *admitted.prompt)
	return preparedCall{input: input}, err
}

func (o *observedInteractionTool) proposedArguments(ctx context.Context, callID string, arguments tool.Arguments) (tool.Arguments, error) {
	activations, err := o.session.callComposition.Activations(ctx, o.session.compositionBindings())
	if err != nil {
		return tool.Arguments{}, err
	}
	if !slices.EqualFunc(activations, o.session.compositionActivations, plugin.Activation.Equal) {
		return tool.Arguments{}, plugin.ErrStale
	}
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeCall, Reference: callID})
	if err != nil {
		return tool.Arguments{}, err
	}
	calling, err := framecall.WithInvocation(ctx, invocation)
	if err != nil {
		return tool.Arguments{}, err
	}
	proposal, err := o.session.callComposition.PrepareToolProposal(calling, o.session.toolProposals, corechat.ToolCall{ID: callID, Name: o.contract.Name(), Arguments: arguments.Canonical()})
	if err != nil {
		return tool.Arguments{}, err
	}
	return tool.ParseArguments(proposal.Arguments)
}

func (o *observedInteractionTool) resumePreparedTool(callID string, continued toolcontract.Continuation, admission toolcontract.Admission) (preparedCall, error) {
	interrupt, resolution, err := runinput.Resolve(continued)
	if err != nil {
		return preparedCall{}, err
	}
	storedName, arguments := interrupt.ToolCall()
	if storedName != o.contract.Name() {
		return preparedCall{}, errors.New("execution: continued Tool input belongs to another Tool")
	}
	switch prompt := interrupt.(type) {
	case runs.QuestionPrompt:
		admission.Continuation = &continued
		return o.bindCall(arguments, admission)
	case runs.ApprovalPrompt:
		if err := validateToolApprovalPrompt(o.authorizationRequest(callID, arguments), prompt); err != nil {
			return preparedCall{}, err
		}
		return o.resolveToolApproval(arguments, resolution, admission)
	default:
		return preparedCall{}, errors.New("execution: continued Tool input has an unsupported kind")
	}
}

func (o *observedInteractionTool) resolveToolApproval(arguments tool.Arguments, resolution run.InterruptResolution, admission toolcontract.Admission) (preparedCall, error) {
	verdict := resolution.Approval()
	if verdict == nil {
		return preparedCall{}, errors.New("execution: expected Tool approval answer")
	}
	if verdict.Decision() != approval.Allow {
		return refuseCall(arguments, refusalReason(verdict.Reason(), userRefusal)), nil
	}
	arguments = verdict.EffectiveArguments(arguments)
	call, err := o.bindCall(arguments, admission)
	if err != nil || call.failure != nil {
		return call, err
	}
	_, err = o.ref.ApprovalSubject(arguments)
	if errors.Is(err, tool.ErrInvalidArguments) {
		return refuseCall(arguments, "invalid effective arguments: "+run.Diagnostic(err)), nil
	}
	if err != nil {
		return preparedCall{}, fmt.Errorf("derive its approved subject: %w", err)
	}
	call.approved = true
	return call, nil
}
