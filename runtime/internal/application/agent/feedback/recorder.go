package feedback

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/sdk/go/extension"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type preparer interface {
	FeedbackSource(context.Context) (extension.AnnotationSource, bool, error)
	PrepareFeedback(context.Context, extension.AnnotationSource, extension.FeedbackDraft) (extension.AnnotationSource, framevalue.JSON, error)
}
type ledger interface {
	Append(ctx context.Context, entry annotation.Entry, ifAbsent bool) error
}

type Command struct {
	Subject      annotation.Subject
	Source       extension.AnnotationSource
	Component    *extension.AnnotationSource
	Position     framevalue.JSON
	SupersedesID string
	IfAbsent     bool
	Payload      framevalue.JSON
}

func (c Command) draft() extension.FeedbackDraft {
	return extension.FeedbackDraft{
		Source:    &c.Source.ContributionSource,
		SessionID: c.Subject.SessionID.String(), RunID: c.Subject.RunID.String(), ItemID: c.Subject.ItemID.String(),
		Payload: c.Payload,
	}
}

type Recorder struct {
	publish invalidation.Publish
	source  preparer
	ledger  ledger
	now     func() time.Time
}

func NewRecorder(source preparer, annotations ledger, now func() time.Time, publish invalidation.Publish) (*Recorder, error) {
	if lo.IsNil(source) || lo.IsNil(annotations) || now == nil || publish == nil {
		return nil, errors.New("feedback: provider, annotation ledger, clock and invalidations are required")
	}
	return &Recorder{publish: publish, source: source, ledger: annotations, now: now}, nil
}

func (r *Recorder) Record(ctx context.Context, in Command, complete operation.Reply[annotation.Entry]) error {
	if operation.Identity(ctx) == "" {
		ctx = operation.Bind(ctx, "feedback.record", "")
	}
	source, content, err := r.source.PrepareFeedback(ctx, in.Source, in.draft())
	if err != nil {
		return err
	}
	if source != in.Source {
		return annotation.ErrConflict
	}
	note := annotation.Entry{CommandID: operation.Identity(ctx), Source: source, Subject: in.Subject, Content: content, CreatedAt: r.now().UTC(), Component: in.Component, Position: in.Position, SupersedesID: in.SupersedesID}
	if err := complete(ctx, func(ctx context.Context) (annotation.Entry, error) {
		// Preparation can outlive its selection. Recheck it in the append transaction.
		current, active, err := r.source.FeedbackSource(ctx)
		if err != nil {
			return annotation.Entry{}, err
		}
		if !active || current != source {
			return annotation.Entry{}, annotation.ErrConflict
		}
		return note, r.ledger.Append(ctx, note, in.IfAbsent)
	}); err != nil {
		return err
	}
	r.publish.Notify(invalidation.InSession(invalidation.Feedback, in.Subject.SessionID))
	return nil
}
