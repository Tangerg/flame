package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) PrepareStart(ctx context.Context, destination authoring.Destination) (protocol.StartTarget, error) {
	if opening := destination.Opening; opening != nil {
		create := &protocol.CreateSessionRequest{}
		if opening.Workspace != "" {
			resolved, err := c.Resolve(ctx, opening.Workspace)
			if err != nil {
				return protocol.StartTarget{}, err
			}
			create.WorkspaceID = resolved.ID
		}
		return protocol.StartTarget{Kind: protocol.StartNew, Opening: create}, nil
	}
	session, err := c.sessionInfo(ctx, destination.SessionID)
	if err != nil {
		return protocol.StartTarget{}, classifyError(err)
	}
	return session.StartTarget()
}

// admission still finds a Run that has been removed. An answer about another
// Run than the expected one proves nothing.
func (c *Connection) admission(method string, expected runworkflow.Admission, send func(context.Context, protocol.CommandOptions) (runworkflow.Admission, error)) mutation.Delivery[runworkflow.Admission] {
	return c.delivery(send, func(record protocol.CommandLookup, scope, key string) (runworkflow.Admission, error) {
		sessionID, runID, itemID, err := record.RunReferences(scope, method, key)
		removed := record.Body != nil && record.Body.State == protocol.BodyExpired
		return runworkflow.Admission{SessionID: sessionID, RootRunID: runID, UserItemID: itemID, Retired: removed}, err
	}).Reading(func(found runworkflow.Admission) (runworkflow.Admission, error) {
		if expected.SessionID != "" && found.SessionID != expected.SessionID || expected.RootRunID != "" && found.RootRunID != expected.RootRunID {
			return runworkflow.Admission{}, runtimeContractViolation("%s answered for another run", method)
		}
		return found, nil
	})
}

func (c *Connection) StartRun(input authoring.StartRun) mutation.Delivery[runworkflow.Admission] {
	return c.admission("runs.start", runworkflow.Admission{SessionID: input.Target.SessionID}, func(ctx context.Context, options protocol.CommandOptions) (runworkflow.Admission, error) {
		if err := errors.Join(input.Validate(), c.requireInputCapabilities(input.Input)); err != nil {
			return runworkflow.Admission{}, err
		}
		settings := input.Options
		opts := protocol.RunOptions{RunSettings: protocol.RunSettings{GenerationParams: settings.Generation}}
		if settings.Provider != "" || settings.Model != "" || settings.ReasoningEffort != "" {
			opts.Model = &protocol.SessionModel{Provider: settings.Provider, Model: settings.Model, ReasoningEffort: settings.ReasoningEffort}
		}
		if settings.MaxModelCalls != 0 {
			opts.MaxModelCalls = new(settings.MaxModelCalls)
		}
		started, err := c.client.StartRun(ctx, protocol.StartRunRequest{Target: input.Target, Input: input.Input, Options: &opts}, options)
		if err != nil {
			return runworkflow.Admission{}, err
		}
		return runworkflow.Admission{SessionID: started.SessionID, RootRunID: started.RunID, UserItemID: started.UserItemID}, nil
	})
}

func (c *Connection) SteerRun(input authoring.SteerRun) mutation.Delivery[runworkflow.Admission] {
	return c.admission("runs.steer", runworkflow.Admission{SessionID: input.SessionID, RootRunID: input.RunID}, func(ctx context.Context, options protocol.CommandOptions) (runworkflow.Admission, error) {
		if err := errors.Join(input.Validate(), c.requireInputCapabilities(input.Input)); err != nil {
			return runworkflow.Admission{}, err
		}
		delivery, err := c.client.SteerRun(ctx, protocol.SteerRunRequest{
			SessionKey: protocol.SessionKey{SessionID: input.SessionID, HistoryID: input.HistoryID}, RootRunID: input.RunID, Condition: input.Condition, Input: input.Input,
		}, options)
		if err != nil {
			return runworkflow.Admission{}, err
		}
		return runworkflow.Admission{SessionID: input.SessionID, RootRunID: delivery.RootRunID, UserItemID: delivery.UserItemID}, nil
	})
}

func (c *Connection) CancelRun(ctx context.Context, input protocol.CancelRunRequest) (protocol.Cancellation, error) {
	// A retry by ID and a retry from a view are the same Stop.
	action := struct {
		protocol.SessionKey
		RunID, Reason string
	}{input.SessionKey, input.RunID, input.Reason}
	return c.carryOut(ctx, journal.Write{Method: cancelRun, Action: action}, c.cancellation(input))
}

// CancelOpeningRun stops a Run whose prompt was canceled before the Run was
// known. The queue keeps the command.
func (c *Connection) CancelOpeningRun(ctx context.Context, input protocol.CancelRunRequest, command mutation.Command) (protocol.Cancellation, error) {
	return c.cancellation(input).Resume(ctx, command)
}

const (
	cancelRun = "runs.cancel"
	// The watch reports how a stopped Run ends, so its caller waits for that only briefly.
	cancellationWait = 2 * time.Second
)

func (c *Connection) cancellation(input protocol.CancelRunRequest) mutation.Delivery[protocol.Cancellation] {
	return c.delivery(func(ctx context.Context, options protocol.CommandOptions) (*protocol.Cancellation, error) {
		request := input
		if request.Condition == "" {
			detail, err := c.GetRun(ctx, protocol.GetRunRequest{SessionKey: input.SessionKey, RunID: input.RunID})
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
			request.Condition = action.Condition
		}
		options.WaitMs = new(int(cancellationWait.Milliseconds()))
		return c.client.CancelRun(ctx, request, options)
	}, resultOf[protocol.Cancellation](cancelRun)).Reading(func(result *protocol.Cancellation) (protocol.Cancellation, error) {
		if result == nil || result.RunID != input.RunID {
			return protocol.Cancellation{}, runtimeContractViolation("cancel run did not acknowledge %q", input.RunID)
		}
		return *result, nil
	})
}

func (c *Connection) ReadInputDelivery(ctx context.Context, req protocol.GetInputRequest) (protocol.Delivery, error) {
	input, err := c.client.GetInput(ctx, req)
	if err != nil {
		return protocol.Delivery{}, classifyError(err)
	}
	if input == nil || input.Delivery.UserItemID != req.UserItemID {
		return protocol.Delivery{}, runtimeContractViolation("input does not match the requested delivery")
	}
	return input.Delivery, nil
}
