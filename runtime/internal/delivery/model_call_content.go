package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

const (
	exchangePrefix    = "modelCall."
	exchangeMediaType = "application/json"
)

// exchangeSource names what a recorded model call sent, or what it received.
type exchangeSource struct {
	protocol.SessionKey
	CallID   string `json:"callId"`
	Response bool   `json:"response"`
	Digest   string `json:"digest"`
}

type exchangeReference func(context.Context, exchangeSource, []byte) (*protocol.Content, error)

func referExchange(ctx context.Context, source exchangeSource, exchange modelcall.Exchange, reference exchangeReference) (*protocol.Content, error) {
	data, err := exchangeBody(exchange, source.Response)
	if err != nil {
		return nil, err
	}
	return reference(ctx, source, data)
}

type exchangeMessage struct {
	Role  chat.Role   `json:"role"`
	Parts []chat.Part `json:"parts"`
}

// Only conversation text and portable generation settings may leave the
// journal. System prompts, credentials in provider options, tool data, opaque
// metadata and private reasoning stay behind this boundary.
func exchangeBody(exchange modelcall.Exchange, response bool) ([]byte, error) {
	visible := func(source chat.Message) exchangeMessage {
		out := exchangeMessage{Role: source.Role}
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
		var body chat.Response
		if err := json.Unmarshal([]byte(exchange.Response.String()), &body); err != nil {
			return nil, err
		}
		var out struct {
			Message      *exchangeMessage  `json:"message,omitzero"`
			FinishReason chat.FinishReason `json:"finishReason"`
		}
		out.FinishReason = body.FinishReason
		if body.Message != nil {
			out.Message = new(visible(*body.Message))
		}
		return json.Marshal(out, json.Deterministic(true))
	}
	var body chat.Request
	if err := json.Unmarshal([]byte(exchange.Request.String()), &body); err != nil {
		return nil, err
	}
	var out struct {
		Messages []exchangeMessage `json:"messages"`
		Options  chat.Options      `json:"options,omitzero"`
	}
	for _, message := range body.Messages {
		out.Messages = append(out.Messages, visible(message))
	}
	o := body.Options
	out.Options = chat.Options{Model: o.Model, ReasoningEffort: o.ReasoningEffort, MaxOutputTokens: o.MaxOutputTokens, Temperature: o.Temperature, TopK: o.TopK, TopP: o.TopP, FrequencyPenalty: o.FrequencyPenalty, PresencePenalty: o.PresencePenalty}
	return json.Marshal(out, json.Deterministic(true))
}

func (h *handler) exchangeReference(ctx context.Context, source exchangeSource, data []byte) (*protocol.Content, error) {
	source.Digest = protocol.ContentDigest(data)
	ref, err := h.signReference(ctx, exchangePrefix, source)
	if err != nil {
		return nil, err
	}
	return &protocol.Content{Ref: ref, Purpose: protocol.ContentResult, MediaType: exchangeMediaType, Bytes: strconv.Itoa(len(data)), SHA256: source.Digest}, nil
}

func (h *handler) readExchangeContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	var empty operation.StagedContent
	var source exchangeSource
	if _, delegated := operation.ActorFrom(ctx); delegated || !h.openReference(ctx, exchangePrefix, ref, &source) || !componentHistory(ctx, source.SessionKey, "") {
		return empty, protocol.ErrContentGone
	}
	id, err := identity.ParseSession(source.SessionID)
	if err != nil {
		return empty, protocol.ErrContentGone
	}
	call, found, err := h.Queries.ModelCall(ctx, id, source.HistoryID, source.CallID)
	if errors.Is(err, session.ErrNotFound) || errors.Is(err, sessions.ErrHistoryChanged) || err == nil && !found {
		return empty, protocol.ErrContentGone
	}
	if err != nil {
		return empty, err
	}
	data, err := exchangeBody(call.Exchange, source.Response)
	if err != nil {
		return empty, err
	}
	if protocol.ContentDigest(data) != source.Digest {
		return empty, protocol.ErrContentGone
	}
	return operation.StagedContent{Ref: ref, Data: data, MediaType: exchangeMediaType, SHA256: source.Digest, Purpose: string(protocol.ContentResult)}, nil
}
