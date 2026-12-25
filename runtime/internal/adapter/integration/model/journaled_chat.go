package model

import (
	"cmp"
	"context"
	"errors"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/samber/lo"
	"go.opentelemetry.io/otel/trace"
)

// JournaledResolver opens chat models whose calls the journal records.
type JournaledResolver struct {
	resolver ChatModelResolver
	journal  *CallJournal
}

func NewJournaledResolver(resolver ChatModelResolver, journal *CallJournal) (*JournaledResolver, error) {
	if lo.IsNil(resolver) || journal == nil {
		return nil, errors.New("model: resolver and call journal are required")
	}
	return &JournaledResolver{resolver: resolver, journal: journal}, nil
}

func (r *JournaledResolver) ResolveChat(ctx context.Context, use flamemodel.Use, selection flamemodel.Selection) (ResolvedChat, error) {
	resolved, err := r.resolver.ResolveChat(ctx, selection)
	if err != nil {
		return ResolvedChat{}, err
	}
	return r.record(use, selection, resolved), nil
}

func (r *JournaledResolver) RestoreChat(ctx context.Context, use flamemodel.Use, selection flamemodel.Selection, capture *ProviderCapture) (ResolvedChat, error) {
	resolved, err := r.resolver.RestoreChat(ctx, selection, capture)
	if err != nil {
		return ResolvedChat{}, err
	}
	return r.record(use, selection, resolved), nil
}

func (r *JournaledResolver) record(use flamemodel.Use, selection flamemodel.Selection, resolved ResolvedChat) ResolvedChat {
	recorded := &journaledChat{
		journaledModel: journaledModel{journal: r.journal, use: use, selection: selection, pricing: resolved.pricing},
		inner:          resolved.model,
	}
	stream, streams := resolved.Streamer()
	resolved.model = recorded
	if streams {
		resolved.model = &journaledStream{journaledChat: recorded, stream: stream}
	}
	return resolved
}

type journaledChat struct {
	journaledModel
	inner chat.Model
}

func (m *journaledChat) begin(ctx context.Context, request *chat.Request) (call modelcall.Call, err error) {
	defer func() {
		if err != nil {
			err = &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
		}
	}()
	if request.Options.Model != "" && request.Options.Model != m.selection.Model() {
		return modelcall.Call{}, errors.New("model: request cannot replace the captured selection")
	}
	sent, err := modelcall.ChatRequest(request)
	if err != nil {
		return modelcall.Call{}, err
	}
	call, err = m.journaledModel.begin(ctx, sent)
	if err == nil {
		logRequestDiagnostics(ctx, call, request)
	}
	return call, err
}

func (m *journaledChat) end(ctx context.Context, call modelcall.Call, response *chat.Response, firstOutput *time.Duration, cause error) error {
	logResponseDiagnostics(ctx, call, response)
	var answered *modelcall.Response
	if response != nil {
		captured, err := modelcall.ChatResponse(response)
		if err == nil {
			answered = &captured
		}
		cause = errors.Join(cause, err)
	}
	return m.journaledModel.end(ctx, call, answered, firstOutput, cause)
}

func (m *journaledChat) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	call, err := m.begin(ctx, request)
	if err != nil {
		return nil, err
	}
	response, err := m.inner.Call(ctx, request.Clone())
	if response == nil && err == nil {
		err = errors.New("model: provider returned no response")
	}
	return response, m.end(ctx, call, response, nil, err)
}

type journaledStream struct {
	*journaledChat
	stream chat.Streamer
}

func (m *journaledStream) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	frozen := request.Clone()
	return func(yield func(*chat.ResponseDelta, error) bool) {
		call, err := m.begin(ctx, frozen)
		if err != nil {
			yield(nil, err)
			return
		}
		answer := streamedAnswer{startedAt: call.StartedAt}
		ended := false
		defer func() {
			if !ended {
				m.abandon(ctx, call, &answer)
			}
		}()
		consumed, err := answer.relay(m.stream.Stream(ctx, frozen.Clone()), yield)
		if !consumed {
			return
		}
		response, err := answer.settle(err)
		err = m.end(ctx, call, response, answer.firstOutput, err)
		ended = true
		if err != nil {
			yield(nil, err)
		}
	}
}

func (m *journaledStream) abandon(ctx context.Context, call modelcall.Call, answer *streamedAnswer) {
	response, _ := answer.received.Response()
	cause := errors.Join(frame.ContextError(ctx), errors.New("model: nobody read the answer to its end"))
	trace.SpanFromContext(ctx).RecordError(m.end(ctx, call, response, answer.firstOutput, cause))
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
