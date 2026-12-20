package runtimebinding

import (
	"context"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) GetRunAcceptance(ctx context.Context, query protocol.GetRunAcceptanceRequest) (protocol.RunAcceptance, error) {
	result, err := r.client.GetRunAcceptance(ctx, query, r.callOptions())
	if err != nil {
		return protocol.RunAcceptance{}, classifyError(err)
	}
	if result == nil {
		return protocol.RunAcceptance{}, runtimeContractViolation("run acceptance returned nil")
	}
	return *result, nil
}

func (r *Connection) StartRun(ctx context.Context, input authoring.StartRun) (conversation.SegmentStream, error) {
	if err := input.Validate(); err != nil {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	if err := r.requireInputCapabilities(input.Input); err != nil {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	options, err := r.commandOptionsFor(input.CommandID)
	if err != nil {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	request := protocol.StartRunRequest{
		Input:    input.Input,
		Provider: input.Options.Provider, Model: input.Options.Model,
		ReasoningEffort: input.Options.ReasoningEffort,
	}
	if input.Options.MaxModelCalls != 0 {
		request.MaxModelCalls = new(input.Options.MaxModelCalls)
	}
	if opening := input.Opening; opening != nil {
		request.NewSession = &protocol.RunSessionOpening{SessionID: input.SessionID, RunID: opening.RunID.String()}
		if opening.Workspace != "" {
			resolved, err := r.Resolve(ctx, opening.Workspace)
			if err != nil {
				return conversation.SegmentStream{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
			}
			request.NewSession.WorkspaceID = resolved.ID
		}
	} else {
		request.SessionID = input.SessionID
	}
	if generationParamsPresent(input.Options.Generation) {
		params := input.Options.Clone().Generation
		request.Params = &params
	}
	ack, events, err := r.client.StartRun(ctx, request, options)
	if err != nil {
		return conversation.SegmentStream{}, classifyError(err)
	}
	if ack == nil {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", conversation.ErrInvalidOpeningObservation, runtimeContractViolation("start run omitted its acknowledgement"))
	}
	if !input.MatchesRunID(ack.RunID) {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", conversation.ErrInvalidOpeningObservation, runtimeContractViolation("start run returned a different Run for the new Session"))
	}
	return conversation.SegmentStream{
		RunID: ack.RunID, SegmentID: ack.SegmentID, UserItemID: ack.UserItemID,
		Events: projectEventStream(events, ack.SegmentID),
	}, nil
}

func generationParamsPresent(value protocol.GenerationParams) bool {
	return value.Temperature != nil || value.MaxOutputTokens != nil || value.TopP != nil || len(value.Stop) != 0
}

func (r *Connection) ResumeRun(ctx context.Context, input conversation.ResumeRun) (conversation.SegmentStream, error) {
	if err := input.Validate(); err != nil {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	request := protocol.ResumeRunRequest{RunID: input.RunID, Responses: make([]protocol.InterruptResponse, 0, len(input.Answers))}
	for _, answer := range input.Answers {
		projected, err := projectAnswer(answer)
		if err != nil {
			return conversation.SegmentStream{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
		}
		request.Responses = append(request.Responses, projected)
	}
	options, err := r.commandOptionsFor(input.CommandID)
	if err != nil {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	ack, events, err := r.client.ResumeRun(ctx, request, options)
	if err != nil {
		return conversation.SegmentStream{}, classifyError(err)
	}
	if ack == nil {
		return conversation.SegmentStream{}, fmt.Errorf("%w: %w", conversation.ErrInvalidOpeningObservation, runtimeContractViolation("resume run omitted its acknowledgement"))
	}
	stream := conversation.SegmentStream{RunID: ack.RunID, SegmentID: ack.SegmentID, Events: projectEventStream(events, ack.SegmentID)}
	if ack.UserItemID != nil {
		stream.UserItemID = *ack.UserItemID
	}
	return stream, nil
}

func projectAnswer(value conversation.InterruptAnswer) (protocol.InterruptResponse, error) {
	response := protocol.InterruptResponse{ItemID: value.ItemID}
	switch answer := value.Answer.(type) {
	case conversation.ApprovalAnswer:
		response.Response.Type = protocol.InterruptResponseApproval
		response.Response.Decision = answer.Decision
		response.Response.Reason = answer.Reason
		if answer.ArgumentOverride != nil {
			arguments, err := answer.ArgumentOverride.Object()
			if err != nil {
				return protocol.InterruptResponse{}, fmt.Errorf("answer for item %s: %w", value.ItemID, err)
			}
			response.Response.EditedArgs = arguments
		}
		if answer.Remember != "" {
			response.Response.Remember = &protocol.RememberScope{Scope: answer.Remember}
		}
	case conversation.QuestionAnswer:
		response.Response.Type = protocol.InterruptResponseAnswer
		response.Response.Answers = conversation.CloneAnswers(answer.Values)
	default:
		return protocol.InterruptResponse{}, fmt.Errorf("answer for item %s has unsupported type %T", value.ItemID, value.Answer)
	}
	if err := protocol.ValidateWireTree(response); err != nil {
		return protocol.InterruptResponse{}, fmt.Errorf("answer for item %s violates runtime wire contract: %w", value.ItemID, err)
	}
	return response, nil
}

func (r *Connection) SubscribeRun(ctx context.Context, input conversation.SubscribeRun) (conversation.SegmentStream, error) {
	if err := input.Validate(); err != nil {
		return conversation.SegmentStream{}, err
	}
	if input.Snapshot {
		return r.subscribeSnapshot(ctx, input)
	}
	stream, _, err := r.subscribeRun(ctx, input)
	return stream, err
}

func (r *Connection) subscribeRun(ctx context.Context, input conversation.SubscribeRun) (conversation.SegmentStream, *protocol.SessionSnapshot, error) {
	options := protocol.RunSubscriptionOptions{RequestMeta: r.meta, AfterEventID: input.AfterEventID}
	request := protocol.SubscribeRunRequest{RunID: input.RunID, SegmentID: input.SegmentID}
	if input.Snapshot {
		request.Snapshot = &protocol.ItemReadWindow{}
	}
	ack, events, err := r.client.SubscribeRun(ctx, request, options)
	if err != nil {
		return conversation.SegmentStream{}, nil, classifyError(err)
	}
	if ack == nil || events == nil {
		return conversation.SegmentStream{}, nil, runtimeContractViolation("subscribe run returned an incomplete stream")
	}
	if (ack.Snapshot != nil) != input.Snapshot {
		return conversation.SegmentStream{}, nil, runtimeContractViolation("subscribe run snapshot does not match the request")
	}
	headEventID := ""
	if ack.HeadEventID != nil {
		headEventID = *ack.HeadEventID
	}
	stream := conversation.SegmentStream{
		RunID: ack.RunID, SegmentID: ack.SegmentID, HeadEventID: headEventID,
		Events: projectEventStream(events, ack.SegmentID),
	}
	if err := stream.ValidateSubscription(); err != nil {
		return conversation.SegmentStream{}, nil, runtimeContractViolation("subscribe run returned an invalid stream: %v", err)
	}
	if stream.RunID != input.RunID || stream.SegmentID != input.SegmentID {
		return conversation.SegmentStream{}, nil, runtimeContractViolation(
			"subscribe run returned segment %s/%s for %s/%s",
			stream.RunID, stream.SegmentID, input.RunID, input.SegmentID,
		)
	}
	return stream, ack.Snapshot, nil
}

func (r *Connection) CancelRun(ctx context.Context, input conversation.CancelRun) (protocol.Cancellation, error) {
	if err := input.Validate(); err != nil {
		return protocol.Cancellation{}, err
	}
	options, err := r.commandOptionsFor(input.CommandID)
	if err != nil {
		return protocol.Cancellation{}, err
	}
	result, err := r.client.CancelRun(ctx, input.Request(), options)
	if err != nil {
		return protocol.Cancellation{}, classifyError(err)
	}
	if result == nil || result.RunID != input.RunID {
		return protocol.Cancellation{}, runtimeContractViolation("cancel run did not acknowledge %q", input.RunID)
	}
	return *result, nil
}

func (r *Connection) SteerRun(ctx context.Context, input authoring.SteerRun) (protocol.Delivery, error) {
	if err := input.Validate(); err != nil {
		return protocol.Delivery{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	if err := r.requireInputCapabilities(input.Input); err != nil {
		return protocol.Delivery{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	options, err := r.commandOptionsFor(input.CommandID)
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

func projectEventStream(source iter.Seq2[protocol.RunEvent, error], streamSegmentID string) conversation.EventStream {
	if source == nil {
		return nil
	}
	return func(yield func(conversation.RunEvent, error) bool) {
		for value, streamErr := range source {
			if streamErr != nil {
				yield(conversation.RunEvent{}, classifyError(streamErr))
				return
			}
			projected, include, err := projectEvent(value)
			if err != nil {
				yield(conversation.RunEvent{}, runtimeContractViolation("run stream returned an invalid event: %v", err))
				return
			}
			projected.StreamSegmentID = streamSegmentID
			if include && !yield(projected, nil) {
				return
			}
		}
	}
}
