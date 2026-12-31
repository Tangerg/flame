package model

import (
	"cmp"
	"context"
	"errors"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/samber/lo"
	"go.opentelemetry.io/otel/trace"
)

// JournaledChats are chat models whose calls the journal records.
type JournaledChats struct {
	models  ChatModels
	journal *CallJournal
}

func NewJournaledChats(models ChatModels, journal *CallJournal) (*JournaledChats, error) {
	if lo.IsNil(models) || journal == nil {
		return nil, errors.New("model: chat models and call journal are required")
	}
	return &JournaledChats{models: models, journal: journal}, nil
}

func (j *JournaledChats) ResolveChat(ctx context.Context, use flamemodel.Use, selection flamemodel.Selection, origin modelref.ChatOrigin) (Chat, error) {
	resolved, err := j.models.ResolveChat(ctx, selection)
	if err != nil {
		return Chat{}, err
	}
	if err := origin.Admit(resolved.config.Provider.InteractiveOnly); err != nil {
		return Chat{}, SelectionFailure(selection, err)
	}
	resolved.config.Streamer = &journaledChat{
		journaledModel: journaledModel{journal: j.journal, use: use, selection: selection, profile: resolved.config.Provider.Profile},
		next:           resolved.config.Streamer,
	}
	return resolved, nil
}

func (j *JournaledChats) Pending(ctx context.Context, selection flamemodel.Selection) error {
	return j.models.Pending(ctx, selection)
}

type journaledChat struct {
	journaledModel
	next chat.Streamer
}

func (c *journaledChat) begin(ctx context.Context, request *chat.Request) (modelcall.Call, error) {
	sent, err := modelcall.ChatRequest(request)
	if err != nil {
		return modelcall.Call{}, err
	}
	call, err := c.journaledModel.begin(ctx, sent)
	if err == nil {
		logRequestDiagnostics(ctx, call, request)
	}
	return call, err
}

func (c *journaledChat) end(ctx context.Context, call modelcall.Call, response *chat.Response, firstOutput *time.Duration, cause error) error {
	logResponseDiagnostics(ctx, call, response)
	var answered *modelcall.Response
	if response != nil {
		captured, err := modelcall.ChatResponse(response)
		if err == nil {
			answered = &captured
		}
		cause = errors.Join(cause, err)
	}
	return c.journaledModel.end(ctx, call, answered, firstOutput, cause)
}

func (c *journaledChat) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	frozen := request.Clone()
	return func(yield func(*chat.ResponseDelta, error) bool) {
		call, err := c.begin(ctx, frozen)
		if err != nil {
			yield(nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err})
			return
		}
		answer := streamedAnswer{startedAt: call.StartedAt}
		ended := false
		defer func() {
			if !ended {
				c.abandon(ctx, call, &answer)
			}
		}()
		consumed, err := answer.relay(c.next.Stream(ctx, frozen.Clone()), yield)
		if !consumed {
			return
		}
		response, err := answer.settle(err)
		err = c.end(ctx, call, response, answer.firstOutput, err)
		ended = true
		if err != nil {
			yield(nil, err)
		}
	}
}

func (c *journaledChat) abandon(ctx context.Context, call modelcall.Call, answer *streamedAnswer) {
	response, _ := answer.received.Response()
	cause := errors.Join(frame.ContextError(ctx), errors.New("model: nobody read the answer to its end"))
	trace.SpanFromContext(ctx).RecordError(c.end(ctx, call, response, answer.firstOutput, cause))
}

// streamedAnswer is what a streaming call has delivered so far.
type streamedAnswer struct {
	startedAt   time.Time
	firstOutput *time.Duration
	received    chat.ResponseAccumulator
}

func (a *streamedAnswer) relay(sequence iter.Seq2[*chat.ResponseDelta, error], yield func(*chat.ResponseDelta, error) bool) (consumed bool, err error) {
	if sequence == nil {
		return true, errors.New("model: provider returned no stream")
	}
	for delta, cause := range sequence {
		if cause != nil {
			return true, cause
		}
		if cause := a.received.Add(delta); cause != nil {
			return true, cause
		}
		if a.firstOutput == nil && hasOutput(delta) {
			a.firstOutput = new(time.Since(a.startedAt))
		}
		if !yield(delta, nil) {
			return false, nil
		}
	}
	return true, nil
}

func (a *streamedAnswer) settle(err error) (*chat.Response, error) {
	if a.received.HasDeltas() {
		err = coreinvocation.OutputObserved.Reconcile(err)
	}
	response, responseErr := a.received.Response()
	if responseErr != nil {
		return nil, cmp.Or(err, responseErr)
	}
	return response, err
}

func hasOutput(delta *chat.ResponseDelta) bool {
	for _, part := range delta.Parts {
		switch part.Kind {
		case chat.PartDeltaText, chat.PartDeltaRefusal, chat.PartDeltaMedia, chat.PartDeltaToolCall:
			return true
		case chat.PartDeltaReasoning:
			if part.Text != "" {
				return true
			}
		}
	}
	return false
}
