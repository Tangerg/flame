package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/agent/feedback"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (s *Handler) commitFeedback(ctx context.Context, in protocol.FeedbackRequest, outcome atomicOutcome) error {
	complete := atomicReply(outcome.complete, func(note annotation.Entry) ([]byte, error) {
		value, err := presentAnnotation(note)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, value)
	})
	cmd, err := s.feedbackCommand(ctx, in)
	if err != nil {
		return err
	}
	if s.feedback == nil {
		return protocol.ErrWorkflowUnavailable
	}
	err = s.feedback.Record(ctx, cmd, func(ctx context.Context, write func(context.Context) (annotation.Entry, error)) error {
		return complete(ctx, func(tx context.Context) (annotation.Entry, error) {
			// Preparation is external. Verify that the same committed item and
			// publication still authorize this write in the receipt transaction.
			if _, err := s.feedbackCommand(tx, in); err != nil {
				return annotation.Entry{}, err
			}
			current, err := s.feedbackProvider(tx)
			if err != nil {
				return annotation.Entry{}, err
			}
			if current == nil || *current != in.Source {
				return annotation.Entry{}, protocol.ErrSourceChanged
			}
			return write(tx)
		})
	})
	switch {
	case errors.Is(err, annotation.ErrConflict), errors.Is(err, plugin.ErrStale):
		return protocol.ErrSourceChanged
	case errors.Is(err, plugin.ErrUnavailable):
		return protocol.ErrWorkflowUnavailable
	case errors.Is(err, plugin.ErrInvalid):
		return protocol.ErrPluginRefused
	default:
		return err
	}
}

func feedbackProvider(source extension.AnnotationSource) protocol.Source {
	return protocol.Source{InstallationID: source.InstallationID, Release: source.Release, ContributionID: source.Contribution, Contract: source.ContractReference, ContractDigest: source.ContractDigest}
}

func annotationSource(source protocol.Source) extension.AnnotationSource {
	return extension.AnnotationSource{ContributionSource: extension.ContributionSource{InstallationID: source.InstallationID, Contribution: source.ContributionID, Release: source.Release}, ContractReference: source.Contract, ContractDigest: source.ContractDigest}
}

func (s *Handler) feedbackProvider(ctx context.Context) (*protocol.Source, error) {
	if _, delegated := operation.ActorFrom(ctx); delegated || s.feedback == nil {
		return nil, nil
	}
	source, active, err := s.feedback.Source(ctx)
	if err != nil || !active {
		return nil, err
	}
	return new(feedbackProvider(source)), nil
}

func itemEvidence(item protocol.Item) (*protocol.FeedbackTarget, error) {
	if item.State == protocol.ItemOpen {
		return nil, nil
	}
	// References may rotate. The underlying digest, not the access token,
	// identifies the observed bytes across restarts and disclosure scopes.
	body := protocol.ItemBody{Type: item.Body.Type}
	stable := func(value *protocol.Content) *protocol.Content {
		if value == nil {
			return nil
		}
		copy := *value
		copy.Ref = ""
		copy.ExpiresAt = time.Time{}
		return &copy
	}
	blocks := func(parts []protocol.Block) []protocol.Block {
		out := append([]protocol.Block(nil), parts...)
		for i, part := range out {
			out[i].Content = stable(part.Content)
		}
		return out
	}
	// An observation may only bind settled evidence. Delivery, effect
	// resolution, the set of child runs and presentation fields evolve
	// independently and cannot change the identity of an annotation.
	b := item.Body
	switch b.Type {
	case protocol.BodyMessage:
		body.Blocks, body.Phase = blocks(b.Blocks), b.Phase
	case protocol.BodyTool:
		body.Tool, body.Arguments, body.Decisions = b.Tool, b.Arguments, b.Decisions
		body.Result, body.Structured, body.ResultRef = blocks(b.Result), b.Structured, stable(b.ResultRef)
		body.Problem = b.Problem
	case protocol.BodyPrompt:
		body.Prompt, body.Plan, body.Decisions, body.Result = b.Prompt, b.Plan, b.Decisions, blocks(b.Result)
	case protocol.BodyCompaction:
		body.ThroughItemID, body.Summary = b.ThroughItemID, b.Summary
	default:
		return nil, nil
	}
	evidence := struct {
		SessionID, RunID, ItemID string
		Kind                     protocol.ItemKind
		State                    protocol.ItemState
		Body                     protocol.ItemBody
	}{item.SessionID, item.RunID, item.ID, item.Kind, item.State, body}
	data, err := json.Marshal(evidence, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	return &protocol.FeedbackTarget{Ref: protocol.Ref{Type: "Item", ID: item.ID}, Digest: protocol.ContentDigest(data)}, nil
}

func offerFeedback(item *protocol.Item, source *protocol.Source) error {
	if source == nil {
		return nil
	}
	target, err := itemEvidence(*item)
	if err != nil || target == nil {
		return err
	}
	target.Sources = []protocol.Source{*source}
	item.Feedback = target
	return nil
}

type observationPosition struct {
	Block    *int                     `json:"block,omitzero"`
	Span     *protocol.Span           `json:"span,omitzero"`
	Location *protocol.ReviewLocation `json:"location,omitzero"`
}

func validSpan(text string, span protocol.Span) bool {
	lines := strings.Split(text, "\n")
	valid := func(line, column int) bool {
		return line >= 1 && line <= len(lines) && column >= 1 && column <= utf8.RuneCountInString(lines[line-1])+1
	}
	return valid(span.StartLine, span.StartColumn) && valid(span.EndLine, span.EndColumn) && (span.EndLine > span.StartLine || span.EndLine == span.StartLine && span.EndColumn > span.StartColumn)
}

func (s *Handler) feedbackCommand(ctx context.Context, in protocol.FeedbackRequest) (feedback.Command, error) {
	var zero feedback.Command

	if in.Target.Type != "Item" || in.Target.ID == "" || in.HistoryID == "" {
		return zero, protocol.ErrInvalidParams
	}
	source := annotationSource(in.Source)
	if err := source.Validate(); err != nil {
		return zero, protocol.InvalidParameters(err)
	}
	payload, err := framevalue.ParseJSON(in.Payload)
	if err != nil {
		return zero, protocol.InvalidParameters(err)
	}
	row, err := s.readItem(ctx, protocol.GetItemRequest{SessionKey: in.SessionKey, ItemID: in.Target.ID})
	if errors.Is(err, protocol.ErrItemNotCommitted) {
		return zero, protocol.ErrSourceUnsettled
	}
	if err != nil {
		return zero, err
	}
	item, err := s.items().publicItem(ctx, row)
	if err != nil {
		return zero, err
	}
	target, err := itemEvidence(item)
	if err != nil {
		return zero, err
	}
	if target == nil {
		return zero, protocol.ErrSourceUnsettled
	}
	if target.Digest != in.Digest {
		return zero, protocol.ErrSourceChanged
	}
	if (in.Block == nil) != (in.Span == nil) || in.Location != nil && in.Block != nil {
		return zero, protocol.ErrLocationInvalid
	}
	if in.Block != nil {
		blocks := item.Body.Blocks
		if item.Body.Type == protocol.BodyTool {
			blocks = item.Body.Result
		}
		if *in.Block < 0 || *in.Block >= len(blocks) || blocks[*in.Block].Kind != protocol.BlockText || !validSpan(blocks[*in.Block].Text, *in.Span) {
			return zero, protocol.ErrLocationInvalid
		}
	}
	if in.Location != nil {
		if err := s.validateReviewLocation(ctx, in.SessionKey, *in.Location); err != nil {
			return zero, err
		}
	}
	encoded, err := json.Marshal(observationPosition{in.Block, in.Span, in.Location}, json.Deterministic(true))
	if err != nil {
		return zero, err
	}
	position, err := framevalue.ParseJSON(encoded)
	if err != nil {
		return zero, err
	}
	actor, err := callerActor(ctx)
	if err != nil {
		return zero, err
	}
	author := annotation.Author{ID: actor.ID, ContextDigest: actor.ContextDigest}
	switch actor.Kind {
	case protocol.ActorOwner:
	case protocol.ActorComponent:
		if actor.Source == nil {
			return zero, protocol.ErrSourceChanged
		}
		author.Component = new(annotationSource(*actor.Source))
	default:
		return zero, protocol.ErrWorkflowUnavailable
	}
	return feedback.Command{Subject: annotation.Subject{SessionID: row.SessionID(), RunID: row.RunID(), ItemID: row.ID(), HistoryID: row.HistoryID, Digest: target.Digest}, Author: author, Source: source, Payload: payload, Position: position, SupersedesID: in.SupersedesID}, nil
}

func presentAnnotation(note annotation.Entry) (*protocol.Annotation, error) {
	var position observationPosition
	if err := decodeStoredJSON(note.Position.Bytes(), &position); err != nil {
		return nil, err
	}
	actor := protocol.Actor{Kind: protocol.ActorOwner, ID: note.Author.ID}
	if component := note.Author.Component; component != nil {
		actor.Kind = protocol.ActorComponent
		actor.ContextDigest = note.Author.ContextDigest
		actor.Source = new(feedbackProvider(*component))
	}
	return &protocol.Annotation{ID: note.CommandID, SessionID: note.Subject.SessionID.String(), Author: actor, CreatedAt: note.CreatedAt,
		Observation: protocol.Observation{Target: protocol.Ref{Type: "Item", ID: note.Subject.ItemID.String()}, Digest: note.Subject.Digest, Source: feedbackProvider(note.Source), Payload: note.Content.Bytes(), Block: position.Block, Span: position.Span, Location: position.Location, SupersedesID: note.SupersedesID}}, nil
}
