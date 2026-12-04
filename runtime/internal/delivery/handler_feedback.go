package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/application/agent/feedback"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (s *Handler) CreateFeedback(ctx context.Context, in protocol.FeedbackRequest) error {
	command, err := feedbackCommand(in)
	if err != nil {
		return err
	}
	return wirePluginError(s.feedback.Record(ctx, command))
}

func (s *Handler) commitFeedback(ctx context.Context, in protocol.FeedbackRequest, outcome atomicOutcome) error {
	command, err := feedbackCommand(in)
	if err != nil {
		return err
	}
	write, err := s.feedback.Prepare(ctx, command)
	if errors.Is(err, plugin.ErrInvalid) {
		return outcome.settleRefusal(ctx, wirePluginError(err))
	}
	if err != nil {
		return wirePluginError(err)
	}
	return outcome.acknowledgement()(ctx, func(tx context.Context) (struct{}, error) {
		return struct{}{}, write(tx)
	})
}

func feedbackCommand(in protocol.FeedbackRequest) (feedback.Command, error) {
	sessionID, err := optionalSessionParameter(in.SessionID)
	if err != nil {
		return feedback.Command{}, err
	}
	runID, err := optionalRunParameter(in.RunID)
	if err != nil {
		return feedback.Command{}, err
	}
	itemID, err := wireIdentity("itemId", in.ItemID, identity.ParseOptionalItem)
	if err != nil {
		return feedback.Command{}, err
	}
	payload, err := framevalue.ParseJSON([]byte(in.Payload))
	if err != nil {
		return feedback.Command{}, protocol.InvalidParameters(err)
	}
	return feedback.Command{
		Subject: annotation.Subject{SessionID: sessionID, RunID: runID, ItemID: itemID},
		Source:  in.Source, Payload: payload,
	}, nil
}
