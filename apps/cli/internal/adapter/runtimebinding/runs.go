package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) PrepareStart(ctx context.Context, destination authoring.Destination) (protocol.StartTarget, error) {
	if opening := destination.Opening; opening != nil {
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
	session, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: destination.SessionID})
	if err != nil {
		return protocol.StartTarget{}, classifyError(err)
	}
	action := session.Current.Start
	if !action.Allowed() {
		if session.Current.Active != nil {
			return protocol.StartTarget{}, conversation.ErrSessionBusy
		}
		if action.Reason == string(protocol.ErrEffectUnresolved) {
			return protocol.StartTarget{}, conversation.ErrSessionHeld
		}
		return protocol.StartTarget{}, fmt.Errorf("start refused: %s", action.Reason)
	}
	return protocol.StartTarget{Kind: protocol.StartExisting, SessionID: session.ID, HistoryID: session.HistoryID, Condition: action.Condition}, nil
}

// admission still finds a Run that has been removed. An answer about another
// Run than the expected one proves nothing.
func (r *Connection) admission(method string, expected run.Admission, send func(context.Context, protocol.CommandOptions) (run.Admission, error)) mutation.Delivery[run.Admission] {
	return r.delivery(send, func(record protocol.CommandLookup, scope, key string) (run.Admission, error) {
		sessionID, runID, itemID, err := record.RunReferences(scope, method, key)
		removed := record.Body != nil && record.Body.State == protocol.BodyExpired
		return run.Admission{SessionID: sessionID, RootRunID: runID, UserItemID: itemID, Retired: removed}, err
	}).Reading(func(found run.Admission) (run.Admission, error) {
		if expected.SessionID != "" && found.SessionID != expected.SessionID || expected.RootRunID != "" && found.RootRunID != expected.RootRunID {
			return run.Admission{}, runtimeContractViolation("%s answered for another run", method)
		}
		return found, nil
	})
}

func (r *Connection) StartRun(input authoring.StartRun) mutation.Delivery[run.Admission] {
	return r.admission("runs.start", run.Admission{SessionID: input.Target.SessionID}, func(ctx context.Context, options protocol.CommandOptions) (run.Admission, error) {
		if err := errors.Join(input.Validate(), r.requireInputCapabilities(input.Input)); err != nil {
			return run.Admission{}, err
		}
		settings := input.Options
		opts := protocol.RunOptions{RunSettings: protocol.RunSettings{GenerationParams: settings.Generation}}
		if settings.Provider != "" || settings.Model != "" || settings.ReasoningEffort != "" {
			opts.Model = &protocol.SessionModel{Provider: settings.Provider, Model: settings.Model, ReasoningEffort: settings.ReasoningEffort}
		}
		if settings.MaxModelCalls != 0 {
			opts.MaxModelCalls = new(settings.MaxModelCalls)
		}
		started, err := r.client.StartRun(ctx, protocol.StartRunRequest{Target: input.Target, Input: input.Input, Options: &opts}, options)
		if err != nil {
			return run.Admission{}, err
		}
		return run.Admission{SessionID: started.SessionID, RootRunID: started.RunID, UserItemID: started.UserItemID}, nil
	})
}

func (r *Connection) SteerRun(input authoring.SteerRun) mutation.Delivery[run.Admission] {
	return r.admission("runs.steer", run.Admission{SessionID: input.SessionID, RootRunID: input.RunID}, func(ctx context.Context, options protocol.CommandOptions) (run.Admission, error) {
		if err := errors.Join(input.Validate(), r.requireInputCapabilities(input.Input)); err != nil {
			return run.Admission{}, err
		}
		delivery, err := r.client.SteerRun(ctx, protocol.SteerRunRequest{
			SessionKey: protocol.SessionKey{SessionID: input.SessionID, HistoryID: input.HistoryID}, RootRunID: input.RunID, Condition: input.Condition, Input: input.Input,
		}, options)
		if err != nil {
			return run.Admission{}, err
		}
		return run.Admission{SessionID: input.SessionID, RootRunID: delivery.RootRunID, UserItemID: delivery.UserItemID}, nil
	})
}

func (r *Connection) CancelRun(ctx context.Context, input conversation.CancelRun) (protocol.Cancellation, error) {
	return r.carryOut(ctx, journal.Write{Method: cancelRun, Action: input}, r.cancellation(input))
}

// CancelOpeningRun stops a Run whose prompt was canceled before the Run was
// known. The queue keeps the command.
func (r *Connection) CancelOpeningRun(ctx context.Context, input conversation.CancelRun, command mutation.Command) (protocol.Cancellation, error) {
	return r.cancellation(input).Resume(ctx, command)
}

const (
	cancelRun = "runs.cancel"
	// The watch reports how a stopped Run ends, so its caller waits for that only briefly.
	cancellationWait = 2 * time.Second
)

func (r *Connection) cancellation(input conversation.CancelRun) mutation.Delivery[protocol.Cancellation] {
	return r.delivery(func(ctx context.Context, options protocol.CommandOptions) (*protocol.Cancellation, error) {
		detail, err := r.GetRun(ctx, protocol.GetRunRequest{SessionKey: input.SessionKey, RunID: input.RunID})
		if err != nil {
			return nil, err
		}
		target, action := detail.Run, detail.Run.Actions.Cancel
		switch {
		case target.Outcome != nil:
			return &protocol.Cancellation{RunID: target.ID, State: protocol.CancellationAlreadyEnded, Outcome: target.Outcome}, nil
		case target.Stopping:
			return &protocol.Cancellation{RunID: target.ID, State: protocol.CancellationRequested}, nil
		case !action.Allowed():
			return nil, fmt.Errorf("run cannot be canceled: %s", action.Reason)
		}
		options.WaitMs = new(int(cancellationWait.Milliseconds()))
		request := protocol.CancelRunRequest{SessionKey: input.SessionKey, RunID: input.RunID, Reason: input.Reason, Condition: action.Condition}
		return r.client.CancelRun(ctx, request, options)
	}, resultOf[protocol.Cancellation](cancelRun)).Reading(func(result *protocol.Cancellation) (protocol.Cancellation, error) {
		if result == nil || result.RunID != input.RunID {
			return protocol.Cancellation{}, runtimeContractViolation("cancel run did not acknowledge %q", input.RunID)
		}
		return *result, nil
	})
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
