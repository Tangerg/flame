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
	if item.State == protocol.ItemOpen || item.Body.Type == protocol.BodyRestricted {
		return nil, nil
	}
	// References may rotate. The underlying digest, not the access token,
	// identifies the observed bytes across restarts and disclosure scopes.
	body := item.Body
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
	body.Blocks, body.Result = blocks(body.Blocks), blocks(body.Result)
	body.ResultRef = stable(body.ResultRef)
	item.Body, item.Feedback = body, nil
	data, err := json.Marshal(item, json.Deterministic(true))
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
	source := extension.AnnotationSource{ContributionSource: extension.ContributionSource{InstallationID: in.Source.InstallationID, Contribution: in.Source.ContributionID, Release: in.Source.Release}, ContractReference: in.Source.Contract, ContractDigest: in.Source.ContractDigest}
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
	return feedback.Command{Subject: annotation.Subject{SessionID: row.SessionID(), RunID: row.RunID(), ItemID: row.ID(), HistoryID: row.HistoryID, Digest: target.Digest}, Author: ownerActor().ID, Source: source, Payload: payload, Position: position, SupersedesID: in.SupersedesID}, nil
}

func presentAnnotation(note annotation.Entry) (*protocol.Annotation, error) {
	var position observationPosition
	if err := decodeStoredJSON(note.Position.Bytes(), &position); err != nil {
		return nil, err
	}
	return &protocol.Annotation{ID: note.CommandID, SessionID: note.Subject.SessionID.String(), Author: protocol.Actor{Kind: protocol.ActorOwner, ID: note.Author}, CreatedAt: note.CreatedAt,
		Observation: protocol.Observation{Target: protocol.Ref{Type: "Item", ID: note.Subject.ItemID.String()}, Digest: note.Subject.Digest, Source: feedbackProvider(note.Source), Payload: note.Content.Bytes(), Block: position.Block, Span: position.Span, Location: position.Location, SupersedesID: note.SupersedesID}}, nil
}
