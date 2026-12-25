package runtimebinding

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) GetCommand(ctx context.Context, query protocol.GetCommandRequest) (protocol.CommandLookup, error) {
	result, err := r.client.GetCommand(ctx, query)
	if err != nil {
		return protocol.CommandLookup{}, classifyError(err)
	}
	if result == nil || result.Key != query.Key {
		return protocol.CommandLookup{}, runtimeContractViolation("command lookup returned the wrong key")
	}
	return *result, nil
}

func (r *Connection) PrepareStart(ctx context.Context, input authoring.RunStartParameters) (protocol.StartTarget, error) {
	if opening := input.Opening; opening != nil {
		create := &protocol.CreateSessionRequest{}
		if opening.Workspace != "" {
			resolved, err := r.Resolve(ctx, opening.Workspace)
			if err != nil {
				return protocol.StartTarget{}, err
			}
			create.WorkspaceID = resolved.ID
		}
		return protocol.StartTarget{Kind: protocol.StartNew, Opening: create}, nil
	}
	session, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: input.SessionID})
	if err != nil {
		return protocol.StartTarget{}, classifyError(err)
	}
	action := session.Current.Start
	if !action.Allowed || action.Condition == nil {
		if session.Current.Active != nil {
			return protocol.StartTarget{}, conversation.ErrSessionBusy
		}
		if action.Reason == string(protocol.ErrEffectUnresolved) {
			return protocol.StartTarget{}, conversation.ErrSessionHeld
		}
		return protocol.StartTarget{}, fmt.Errorf("start refused: %s", action.Reason)
	}
	return protocol.StartTarget{Kind: protocol.StartExisting, SessionID: session.ID, HistoryID: session.HistoryID, Condition: action.Condition.Token}, nil
}

func (r *Connection) StartRun(ctx context.Context, input authoring.StartRun) (protocol.Started, error) {
	if err := input.Validate(); err != nil {
		return protocol.Started{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	if err := r.requireInputCapabilities(input.Input); err != nil {
		return protocol.Started{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	options, err := r.originalCommandOptions(input.CommandID)
	if err != nil {
		return protocol.Started{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	settings := input.Options
	opts := protocol.RunOptions{RunSettings: protocol.RunSettings{GenerationParams: settings.Generation}}
	if settings.Provider != "" || settings.Model != "" || settings.ReasoningEffort != "" {
		opts.Model = &protocol.SessionModel{Provider: settings.Provider, Model: settings.Model, ReasoningEffort: settings.ReasoningEffort}
	}
	if settings.MaxModelCalls != 0 {
		opts.MaxModelCalls = new(settings.MaxModelCalls)
	}
	request := protocol.StartRunRequest{Target: input.Target, Input: input.Input, Options: &opts}
	ack, err := r.client.StartRun(ctx, request, options)
	if err != nil {
		return protocol.Started{}, classifyError(err)
	}
	if ack == nil || ack.HistoryID == "" || ack.RunID == "" || ack.SessionID == "" || ack.UserItemID == "" || ack.Delivery.RootRunID != ack.RunID || ack.UserItemID != ack.Delivery.UserItemID ||
		input.Target.Kind == protocol.StartExisting && (input.Target.SessionID != ack.SessionID || input.Target.HistoryID != ack.HistoryID) {
		return protocol.Started{}, conversation.ErrInvalidOpeningObservation
	}
	return *ack, nil
}

func (r *Connection) CancelRun(ctx context.Context, input conversation.CancelRun) (protocol.Cancellation, error) {
	result, err := r.write(ctx, workbench.Write{Method: "runs.cancel", Request: input}, func(options protocol.CommandOptions) (*protocol.Cancellation, error) {
		return r.sendCancellation(ctx, input, options)
	})
	return cancellationResult(input.RunID, result, err)
}

// A canceled opening already owns the key in its durable queue entry.
func (r *Connection) CancelOpeningRun(ctx context.Context, input conversation.CancelRun, id authoring.CommandID, mode mutation.Delivery) (protocol.Cancellation, error) {
	options, err := r.originalCommandOptions(id)
	if err != nil {
		return protocol.Cancellation{}, err
	}
	result, err := r.deliver(ctx, mode, "runs.cancel", options, func() (*protocol.Cancellation, error) {
		return r.sendCancellation(ctx, input, options)
	})
	return cancellationResult(input.RunID, result, err)
}

// The watch reports how a stopped Run ends, so its caller waits for that only briefly.
const cancellationWait = 2 * time.Second

func (r *Connection) sendCancellation(ctx context.Context, input conversation.CancelRun, options protocol.CommandOptions) (*protocol.Cancellation, error) {
	detail, err := r.GetRun(ctx, protocol.GetRunRequest{SessionKey: input.SessionKey, RunID: input.RunID})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	run, action := detail.Run, detail.Run.Actions.Cancel
	switch {
	case run.Outcome != nil:
		return &protocol.Cancellation{RunID: run.ID, State: protocol.CancellationAlreadyEnded, Outcome: run.Outcome}, nil
	case run.Stopping:
		return &protocol.Cancellation{RunID: run.ID, State: protocol.CancellationRequested}, nil
	case !action.Allowed || action.Condition == nil:
		return nil, fmt.Errorf("%w: run cannot be canceled: %s", authoring.ErrCommandNotDispatched, action.Reason)
	}
	options.WaitMs = new(int(cancellationWait.Milliseconds()))
	request := protocol.CancelRunRequest{SessionKey: input.SessionKey, RunID: input.RunID, Reason: input.Reason, Condition: action.Condition.Token}
	return r.client.CancelRun(ctx, request, options)
}

func cancellationResult(runID string, result *protocol.Cancellation, err error) (protocol.Cancellation, error) {
	if err != nil {
		return protocol.Cancellation{}, err
	}
	if result == nil || result.RunID != runID {
		return protocol.Cancellation{}, runtimeContractViolation("cancel run did not acknowledge %q", runID)
	}
	return *result, nil
}

func (r *Connection) ReadInputDelivery(ctx context.Context, req protocol.GetInputRequest) (protocol.Delivery, error) {
	input, err := r.client.GetInput(ctx, req)
	if err != nil {
		return protocol.Delivery{}, classifyError(err)
	}
	if input == nil || input.Delivery.UserItemID != req.UserItemID {
		return protocol.Delivery{}, runtimeContractViolation("input does not match the requested delivery")
	}
	return input.Delivery, nil
}

func (r *Connection) SteerRun(ctx context.Context, input authoring.SteerRun) (protocol.Delivery, error) {
	if err := input.Validate(); err != nil {
		return protocol.Delivery{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	if err := r.requireInputCapabilities(input.Input); err != nil {
		return protocol.Delivery{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	options, err := r.originalCommandOptions(input.CommandID)
	if err != nil {
		return protocol.Delivery{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	receipt, err := r.client.SteerRun(ctx, protocol.SteerRunRequest{
		SessionKey: protocol.SessionKey{SessionID: input.SessionID, HistoryID: input.HistoryID}, RootRunID: input.RunID, Condition: input.Condition, Input: input.Input,
	}, options)
	if err != nil {
		return protocol.Delivery{}, classifyError(err)
	}
	if receipt == nil || receipt.RootRunID != input.RunID || receipt.Origin != protocol.DeliverySteer || receipt.UserItemID == "" {
		return protocol.Delivery{}, fmt.Errorf("%w: %w", conversation.ErrSteerReceiptUnavailable, runtimeContractViolation("steer returned a missing or mismatched delivery"))
	}
	return *receipt, nil
}
