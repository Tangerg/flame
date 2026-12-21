package delivery

import (
	"context"
	json "encoding/json/v2"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

const attemptPrefix = "attempt."

type attemptSource struct {
	CallID    string `json:"call"`
	AttemptID string `json:"attempt"`
	Response  bool   `json:"response"`
	Digest    string `json:"digest"`
}

// Only conversation text and portable generation settings may leave the
// journal. System prompts, credentials in provider options, tool data, opaque
// metadata and private reasoning stay behind this boundary.
func attemptBody(observation modelref.EndpointObservation, response bool) ([]byte, error) {
	type message struct {
		Role  chat.Role   `json:"role"`
		Parts []chat.Part `json:"parts"`
	}
	visible := func(source chat.Message) message {
		out := message{Role: source.Role}
		if source.Role == chat.RoleAssistant || source.Role == chat.RoleUser {
			for _, part := range source.Parts {
				if part.Kind == chat.PartText || part.Kind == chat.PartRefusal {
					out.Parts = append(out.Parts, chat.Part{Kind: part.Kind, Text: part.Text})
				}
			}
		}
		return out
	}
	if response {
		body := observation.Response()
		if body == nil {
			return nil, ErrContentGone
		}
		var out struct {
			Message      *message             `json:"message,omitzero"`
			FinishReason chat.FinishReason    `json:"finishReason"`
			Usage        *protocol.TokenUsage `json:"usage,omitzero"`
		}
		out.Usage = reportedUsage(observation.ReportedUsage())
		out.FinishReason = body.FinishReason
		if body.Message != nil {
			out.Message = new(visible(*body.Message))
		}
		return json.Marshal(out, json.Deterministic(true))
	}
	var body chat.Request
	if err := json.Unmarshal([]byte(observation.Snapshot().Invocation.Request.JSON().String()), &body); err != nil {
		return nil, err
	}
	var out struct {
		Messages []message    `json:"messages"`
		Options  chat.Options `json:"options,omitzero"`
	}
	for _, m := range body.Messages {
		out.Messages = append(out.Messages, visible(m))
	}
	o := body.Options
	out.Options = chat.Options{Model: o.Model, ReasoningEffort: o.ReasoningEffort, MaxOutputTokens: o.MaxOutputTokens, Temperature: o.Temperature, TopK: o.TopK, TopP: o.TopP, FrequencyPenalty: o.FrequencyPenalty, PresencePenalty: o.PresencePenalty}
	return json.Marshal(out, json.Deterministic(true))

}

func (s *Handler) attemptReference(ctx context.Context, observation modelref.EndpointObservation, response bool) (*protocol.Content, error) {
	data, err := attemptBody(observation, response)
	if err != nil {
		return nil, err
	}
	source := attemptSource{CallID: observation.CallerID(), AttemptID: observation.Snapshot().Invocation.ID, Response: response, Digest: protocol.ContentDigest(data)}
	ref, err := s.signReference(ctx, attemptPrefix, source)
	if err != nil {
		return nil, err
	}
	return &protocol.Content{Ref: ref, Purpose: protocol.ContentResult, MediaType: "application/json", Bytes: strconv.Itoa(len(data)), SHA256: source.Digest}, nil
}

func (s *Handler) readAttemptContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	var source attemptSource
	if b, ok := operation.ComponentFrom(ctx); ok && b.Effective.ItemID != "" {
		return operation.StagedContent{}, ErrContentGone
	}
	if _, delegated := operation.ActorFrom(ctx); delegated || !s.openReference(ctx, attemptPrefix, ref, &source) {
		return operation.StagedContent{}, ErrContentGone
	}
	row, found, err := s.queries.ModelAttempt(ctx, source.CallID, source.AttemptID)
	if err != nil {
		return operation.StagedContent{}, err
	}
	if !found || !componentSession(ctx, row.Snapshot().Invocation.SessionID.String()) {
		return operation.StagedContent{}, ErrContentGone
	}
	data, err := attemptBody(row, source.Response)
	if err != nil {
		return operation.StagedContent{}, err
	}
	if protocol.ContentDigest(data) != source.Digest {
		return operation.StagedContent{}, ErrContentGone
	}
	return operation.StagedContent{Ref: ref, Data: data, MediaType: "application/json", SHA256: source.Digest, Purpose: string(protocol.ContentResult)}, nil
}
