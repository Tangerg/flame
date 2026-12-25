package execution

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func (i *interactionSession) investigateToolReceipts(ctx context.Context) error {
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return err
	}
	for _, process := range inspection.Processes {
		for _, pending := range unresolvedEffects(process) {
			if err := i.investigateToolReceipt(ctx, pending.Request); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *interactionSession) retainedToolReceipt(request scoperun.EffectRequest) (toolCallCapture, *observedInteractionTool, error) {
	invocation, found, err := i.toolInvocation(request)
	if err != nil || !found {
		return toolCallCapture{}, nil, err
	}
	identity, err := toolInvocationID(invocation)
	if err != nil {
		return toolCallCapture{}, nil, err
	}
	i.state.mu.Lock()
	metadata, retained := i.state.toolMetadata[identity.String()]
	deployments := i.state.deployments
	i.state.mu.Unlock()
	if !retained || metadata.Receipt == nil {
		return toolCallCapture{}, nil, nil
	}
	proof := *metadata.Receipt
	owner := deployments.observedTools[request.ProgramRef()][metadata.Start.Source]
	if request.ID() != proof.EffectID || !owner.matchesReceipt(proof) {
		return toolCallCapture{}, nil, errors.New("execution: Tool receipt source differs from the captured Tool")
	}
	return metadata.toolCallCapture, owner, nil
}

func (o *observedInteractionTool) matchesReceipt(proof toolReceiptEvidence) bool {
	return o != nil && o.receiptRelease != nil && *o.receiptRelease == proof.Release && o.sourceFingerprint == proof.Authority
}

func (i *interactionSession) investigateToolReceipt(ctx context.Context, request scoperun.EffectRequest) error {
	metadata, owner, err := i.retainedToolReceipt(request)
	if err != nil || owner == nil {
		return err
	}
	proof := *metadata.Receipt
	queryCtx, stop := context.WithTimeout(ctx, auxiliaryOperationTimeout)
	result, queryErr := i.toolResults.OriginalToolResult(queryCtx, metadata.Start.Source, proof.Release, proof.Authority, metadata.Start.CallID, metadata.Start.Input.Arguments())
	stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	// An unavailable, absent, conflicting, or malformed receipt proves nothing
	// about the original mutation. The Effect remains Unknown.
	if queryErr != nil {
		slog.WarnContext(ctx, "execution: original Tool result is inconclusive", telemetry.ToolCallID(metadata.Start.CallID), telemetry.Error(queryErr))
		return nil
	}
	if result == nil {
		return nil
	}
	publicationCtx, stop := i.lifetime.publicationContext(ctx)
	defer stop()
	return i.publishToolReceipt(publicationCtx, request, owner, metadata, *result)
}

func (i *interactionSession) publishToolReceipt(ctx context.Context, request scoperun.EffectRequest, owner *observedInteractionTool, capture toolCallCapture, receipt pluginsdk.ToolResult) error {
	result, outcomeErr := owner.outcome(receipt.ToolOutcome())
	failure, _ := toolcontract.ClassifyFailure(outcomeErr)
	projection := owner.projectToolResult(result.Output, failure, nil)
	state := interaction.ResultSucceeded
	switch projection.failure.Kind() {
	case toolcontract.FailureKindRejected:
		state = interaction.ResultRejected
	case toolcontract.FailureKindFailed:
		state = interaction.ResultFailed
	}
	i.presentToolCall(capture.Start.CallID, projection.presentation)
	settlement, err := interaction.SettleToolResult(i.state.deployments.interactions[request.ProgramRef()], request, toolcontract.Result{Output: projection.output}, state)
	if err != nil {
		return err
	}
	err = i.engine.Process(request.ID().Process).ResolveUnknownEffect(ctx, request.ID(), settlement)
	if err != nil && !errors.Is(err, scoperun.ErrProcessFinished) {
		return fmt.Errorf("execution: publish original Tool result: %w", err)
	}
	return nil
}
