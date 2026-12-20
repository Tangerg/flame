package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/google/uuid"
	"github.com/samber/lo"
	"go.opentelemetry.io/otel/trace"
)

type endpointStore interface {
	StartEndpointInvocation(context.Context, modelref.EndpointInvocation, string) error
	SettleEndpointInvocation(context.Context, modelref.EndpointInvocation, modelref.EndpointOutcome) error
	DiscardUnexecutedEndpoint(context.Context, modelref.EndpointInvocation) error
}

type EndpointJournal struct {
	store   endpointStore
	publish invalidation.Publish
}

func NewEndpointJournal(store endpointStore, publish invalidation.Publish) (*EndpointJournal, error) {
	if lo.IsNil(store) || publish == nil {
		return nil, errors.New("model: endpoint store and invalidations are required")
	}
	return &EndpointJournal{store: store, publish: publish}, nil
}

func (j *EndpointJournal) start(ctx context.Context, invocation modelref.EndpointInvocation) error {
	return j.committed(invocation, j.store.StartEndpointInvocation(ctx, invocation, executionctx.EndpointOwner(ctx)))
}

func (j *EndpointJournal) committed(invocation modelref.EndpointInvocation, err error) error {
	if err == nil {
		j.publish.Notify(invalidation.InSession(invalidation.Usage, invocation.SessionID))
	}
	return err
}

type ObservedResolver struct {
	resolver ChatModelResolver
	journal  *EndpointJournal
}

var errCallerRequired = errors.New("model: the calling owner's invocation is required")

func NewObservedResolver(resolver ChatModelResolver, journal *EndpointJournal) (*ObservedResolver, error) {
	if lo.IsNil(resolver) || journal == nil {
		return nil, errors.New("model: resolver and endpoint journal are required")
	}
	return &ObservedResolver{resolver: resolver, journal: journal}, nil
}

func (r *ObservedResolver) ResolveChat(ctx context.Context, selection flamemodel.Selection) (ResolvedChat, error) {
	resolved, err := r.resolver.ResolveChat(ctx, selection)
	if err != nil {
		return ResolvedChat{}, err
	}
	return r.observe(selection, resolved)
}

func (r *ObservedResolver) RestoreChat(ctx context.Context, selection flamemodel.Selection, capture *ProviderCapture) (ResolvedChat, error) {
	resolved, err := r.resolver.RestoreChat(ctx, selection, capture)
	if err != nil {
		return ResolvedChat{}, err
	}
	return r.observe(selection, resolved)
}

func (r *ObservedResolver) observe(selection flamemodel.Selection, resolved ResolvedChat) (ResolvedChat, error) {
	if lo.IsNil(resolved.Model()) {
		return ResolvedChat{}, errors.New("model: resolver returned no endpoint model")
	}
	model := &observedEndpoint{inner: resolved.Model(), journal: r.journal, selection: selection, pricing: resolved.pricing}
	var bound chat.Model = model
	if stream, ok := resolved.Streamer(); ok {
		bound = &streamedEndpoint{observedEndpoint: model, stream: stream}
	}
	return resolved.WithModel(bound)
}

func (r *ObservedResolver) ValidateChatModel(ctx context.Context, selection flamemodel.Selection) error {
	return validateByOpening(ctx, selection, r.ResolveChat)
}

type observedEndpoint struct {
	inner     chat.Model
	journal   *EndpointJournal
	selection flamemodel.Selection
	pricing   accounting.Pricing
}

func (m *observedEndpoint) start(ctx context.Context, request *chat.Request) (modelref.EndpointInvocation, error) {
	captured, err := modelref.CaptureChatRequest(request)
	if err != nil {
		return modelref.EndpointInvocation{}, err
	}
	if request.Options.Model != "" && request.Options.Model != m.selection.Model() {
		return modelref.EndpointInvocation{}, errors.New("model: request cannot replace the captured endpoint selection")
	}
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		return modelref.EndpointInvocation{}, errCallerRequired
	}
	invocation := modelref.EndpointInvocation{ID: modelref.NewEndpointID(uuid.NewString()), Caller: caller, Provider: m.selection.Provider(), Model: m.selection.Model(), SessionID: executionctx.SessionID(ctx), Request: captured, StartedAt: time.Now().UTC()}
	if err := invocation.Validate(); err != nil {
		return modelref.EndpointInvocation{}, err
	}
	if err := m.journal.start(ctx, invocation); err != nil {
		return modelref.EndpointInvocation{}, err
	}
	logRequestDiagnostics(ctx, invocation, request)
	return invocation, nil
}

func (m *observedEndpoint) finish(ctx context.Context, invocation modelref.EndpointInvocation, response *chat.Response, cause error) error {
	logResponseDiagnostics(ctx, invocation, response)
	var cost accounting.Cost
	var pricingErr error
	if response != nil && response.Metadata != nil && response.Metadata.Usage != nil {
		served := response.Metadata.Model
		if served == "" {
			served = invocation.Model
		}
		cost, pricingErr = m.pricing(invocation.Provider, served, response.Metadata.Usage)
	}
	outcome := modelref.EndpointOutcome{Cost: cost}
	if response != nil {
		outcome.Response = modelref.ChatEndpointResponse{Chat: response.Clone()}
	}
	return recordEndpointOutcome(ctx, m.journal, invocation, outcome, cause, pricingErr)
}

func recordEndpointOutcome(ctx context.Context, journal *EndpointJournal, invocation modelref.EndpointInvocation, outcome modelref.EndpointOutcome, cause, pricingErr error) error {
	commitCtx := context.WithoutCancel(ctx)
	execution := coreinvocation.ClassifyFailure(cause)
	outcome.ConfirmedFailure = execution == coreinvocation.FailureFailed
	if outcome.Response == nil && execution == coreinvocation.FailureNotExecuted {
		return journal.committed(invocation, journal.store.DiscardUnexecutedEndpoint(commitCtx, invocation))
	}
	outcome.FinishedAt = time.Now().UTC()
	if err := errors.Join(cause, pricingErr); err != nil {
		outcome.Failure = err.Error()
	}
	return errors.Join(pricingErr, journal.committed(invocation, journal.store.SettleEndpointInvocation(commitCtx, invocation, outcome)))
}

func (m *observedEndpoint) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	invocation, err := m.start(ctx, request)
	if err != nil {
		return nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
	}
	calling, err := endpointContext(ctx, invocation)
	var response *chat.Response
	if err == nil {
		response, err = m.inner.Call(calling, request.Clone())
	} else {
		err = &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
	}
	var admitted *chat.Response
	if response != nil {
		validationErr := response.Validate()
		err = errors.Join(err, validationErr)
		if validationErr == nil {
			admitted = response
		}
	}
	if response == nil && err == nil {
		err = errors.New("model: endpoint returned no response")
	}
	return response, errors.Join(err, m.finish(ctx, invocation, admitted, err))
}

type streamedEndpoint struct {
	*observedEndpoint
	stream chat.Streamer
}

func (m *streamedEndpoint) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	frozen := request.Clone()
	return func(yield func(*chat.ResponseDelta, error) bool) {
		invocation, err := m.start(ctx, frozen)
		if err != nil {
			yield(nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err})
			return
		}
		var accumulated chat.ResponseAccumulator
		settled := false
		defer func() {
			if !settled {
				m.abandon(ctx, invocation, &accumulated)
			}
		}()
		calling, err := endpointContext(ctx, invocation)
		if err != nil {
			refusal := &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
			publicationErr := m.finish(ctx, invocation, nil, refusal)
			settled = true
			yield(nil, errors.Join(refusal, publicationErr))
			return
		}
		consumed, err := m.relay(calling, frozen, &accumulated, yield)
		if !consumed {
			return
		}
		response, err := settledResponse(&accumulated, err)
		publicationErr := m.finish(ctx, invocation, response, err)
		settled = true
		if err = errors.Join(err, publicationErr); err != nil {
			yield(nil, err)
		}
	}
}

func (m *streamedEndpoint) relay(calling context.Context, request *chat.Request, accumulated *chat.ResponseAccumulator, yield func(*chat.ResponseDelta, error) bool) (consumed bool, err error) {
	sequence := m.stream.Stream(calling, request.Clone())
	if sequence == nil {
		return true, errors.New("model: endpoint returned no stream")
	}
	for delta, cause := range sequence {
		if cause != nil {
			return true, cause
		}
		if cause := accumulated.Add(delta); cause != nil {
			return true, cause
		}
		if !yield(delta, nil) {
			return false, nil
		}
	}
	return true, nil
}

func (m *streamedEndpoint) abandon(ctx context.Context, invocation modelref.EndpointInvocation, accumulated *chat.ResponseAccumulator) {
	response, _ := accumulated.Response()
	cause := errors.Join(frame.ContextError(ctx), errors.New("model: endpoint stream consumption stopped"))
	if err := m.finish(ctx, invocation, response, cause); err != nil {
		trace.SpanFromContext(ctx).RecordError(err)
	}
}

// Deltas already reached the caller, so a provider claiming non-execution is unknown.
func settledResponse(accumulated *chat.ResponseAccumulator, err error) (*chat.Response, error) {
	if accumulated.HasDeltas() && coreinvocation.ClassifyFailure(err) == coreinvocation.FailureNotExecuted {
		err = &coreinvocation.Failure{
			Kind: coreinvocation.FailureUnknown, Cause: fmt.Errorf("model: provider reported non-execution after emitting deltas: %w", err),
		}
	}
	response, responseErr := accumulated.Response()
	if responseErr != nil {
		return nil, cmp.Or(err, responseErr)
	}
	return response, err
}

func endpointContext(ctx context.Context, invocation modelref.EndpointInvocation) (context.Context, error) {
	return framecall.WithInvocation(ctx, framecall.Invocation{ID: invocation.ID, Origin: invocation.Caller.Origin, Parent: invocation.Caller.ID, Target: framecall.Target{Scope: extension.ScopeCall, Reference: invocation.ID}})
}
