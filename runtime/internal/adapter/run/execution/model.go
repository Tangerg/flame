package execution

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	corechat "github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/samber/lo"
)

type observedInteractionModel struct {
	model    corechat.Model
	streamer corechat.Streamer
	session  *interactionSession
}

type modelDispatch struct {
	source       modelCallSource
	callID       string
	lateMessages []corechat.Message
}

func (o *observedInteractionModel) request(dispatch modelDispatch) (*corechat.Request, error) {
	sent, err := o.session.material.providerRequest(dispatch.source)
	if err != nil {
		return nil, err
	}
	// Scope may accept steering while preparation is in flight. Those authored
	// messages follow the preparation marker and must reach this physical call.
	sent.Messages = append(sent.Messages, withoutExecutionMetadata(dispatch.lateMessages)...)
	if err := o.session.selectedChat.AdmitInput(sent); err != nil {
		return nil, err
	}
	return sent, nil
}

func (o *observedInteractionModel) Call(
	ctx context.Context,
	request *corechat.Request,
) (*corechat.Response, error) {
	dispatch, err := o.begin(ctx, request)
	if err != nil {
		return nil, err
	}
	invocation, callID := dispatch.source, dispatch.callID
	sent, err := o.request(dispatch)
	if err != nil {
		return nil, o.finishFailedCall(ctx, invocation, callID, runs.ModelObservation{}, nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err})
	}
	ctx = o.session.modelCallContext(ctx, o.session.executorMember(invocation.process), callID)
	ctx, err = pluginmcp.WithInvocation(ctx, framecall.Invocation{ID: callID, Origin: extension.Automatic, Parent: effectInvocationParent(invocation.effect), Target: framecall.Target{Scope: extension.ScopeCall, Reference: callID}})
	if err != nil {
		return nil, o.finishFailedCall(ctx, invocation, callID, runs.ModelObservation{}, nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err})
	}
	response, err := o.model.Call(ctx, sent)
	if err != nil {
		return response, o.finishFailedCall(ctx, invocation, callID, runs.ModelObservation{}, nil, err)
	}
	if response == nil {
		return nil, o.finishFailedCall(ctx, invocation, callID, runs.ModelObservation{}, nil, errors.New("execution: model returned no response"))
	}
	if err := response.Validate(); err != nil {
		return response, o.finishFailedCall(ctx, invocation, callID, runs.ModelObservation{}, nil, err)
	}
	if err := o.complete(ctx, invocation, callID, response, nil); err != nil {
		return response, err
	}
	return response, nil
}

func (o *observedInteractionModel) Stream(
	ctx context.Context,
	request *corechat.Request,
) iter.Seq2[*corechat.ResponseDelta, error] {
	return func(yield func(*corechat.ResponseDelta, error) bool) {
		callCtx := ctx
		dispatch, err := o.begin(callCtx, request)
		if err != nil {
			yield(nil, err)
			return
		}
		invocation, callID := dispatch.source, dispatch.callID
		notExecuted := func(cause error) error {
			return o.finishFailedCall(callCtx, invocation, callID, runs.ModelObservation{}, nil, &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: cause})
		}
		sent, err := o.request(dispatch)
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		streamed := streamedResponse{dispatchedAt: time.Now()}
		callCtx = o.session.modelCallContext(callCtx, o.session.executorMember(invocation.process), callID)
		callCtx, err = pluginmcp.WithInvocation(callCtx, framecall.Invocation{ID: callID, Origin: extension.Automatic, Parent: effectInvocationParent(invocation.effect), Target: framecall.Target{Scope: extension.ScopeCall, Reference: callID}})
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		sequence := o.streamer.Stream(callCtx, sent)
		if sequence == nil {
			yield(nil, o.finishFailedCall(callCtx, invocation, callID, runs.ModelObservation{}, nil,
				errors.New("execution: model streamer returned a nil sequence")))
			return
		}
		var failure error
		var stopped bool
		for chunk, streamErr := range sequence {
			if streamErr == nil {
				streamErr = streamed.add(chunk, time.Now())
			}
			if streamErr != nil {
				failure = streamErr
				break
			}
			if !yield(chunk, nil) {
				stopped = true
				break
			}
		}
		// Every early exit must unwind the physical stream before reading its
		// settled evidence, including errors raised by an outer observer.
		if failure != nil {
			yield(nil, o.finishFailedCall(callCtx, invocation, callID, streamed.observation(), streamed.firstOutputLatencyMillis, failure))
			return
		}
		if stopped {
			if err := o.settleFailedCall(callCtx, invocation, callID, streamed.observation(), streamed.firstOutputLatencyMillis); err != nil {
				// Preserve the settlement failure locally; yielding again violates the stream.
				o.session.effectFailures.record(invocation.effect, err)
			}
			return
		}
		response, err := streamed.accumulated.Response()
		if err != nil {
			yield(nil, o.finishFailedCall(callCtx, invocation, callID, streamed.observation(), streamed.firstOutputLatencyMillis, err))
			return
		}
		if err := o.complete(callCtx, invocation, callID, response, streamed.firstOutputLatencyMillis); err != nil {
			yield(nil, err)
		}
	}
}

type streamedResponse struct {
	accumulated              corechat.ResponseAccumulator
	dispatchedAt             time.Time
	firstOutputLatencyMillis *int64
}

func (s *streamedResponse) add(chunk *corechat.ResponseDelta, receivedAt time.Time) error {
	if err := s.accumulated.Add(chunk); err != nil {
		return err
	}
	if s.firstOutputLatencyMillis == nil && hasModelOutput(chunk) {
		s.firstOutputLatencyMillis = new(receivedAt.Sub(s.dispatchedAt).Milliseconds())
	}
	return nil
}

func (s *streamedResponse) observation() runs.ModelObservation {
	return runs.ObserveModelOutput(s.accumulated.Parts())
}

func (o *observedInteractionModel) finishFailedCall(
	ctx context.Context,
	invocation modelCallSource,
	callID string,
	observation runs.ModelObservation,
	firstOutputLatencyMillis *int64,
	cause error,
) error {
	projectionErr := o.settleFailedCall(ctx, invocation, callID, observation, firstOutputLatencyMillis)
	return o.stopFailedCall(ctx, invocation, cause, projectionErr)
}

func (o *observedInteractionModel) endpoint(ctx context.Context, callID string) (*modelref.EndpointObservation, error) {
	row, found, err := o.session.modelEvidence.EndpointForCaller(ctx, callID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	record := row.Snapshot()
	if record.Invocation.Caller.ID != callID || record.Invocation.Provider != o.session.start.ModelSelection.Provider() || record.Invocation.Model != o.session.start.ModelSelection.Model() {
		return nil, errors.New("execution: physical model evidence differs from captured call")
	}
	return &row, nil
}

func (o *observedInteractionModel) stopFailedCall(ctx context.Context, invocation modelCallSource, cause, projectionErr error) error {
	if projectionErr == nil {
		if cause != nil && !errors.Is(cause, context.Canceled) && !errors.Is(cause, context.DeadlineExceeded) {
			if err := o.session.rememberModelFailure(invocation.process, cause); err != nil {
				return errors.Join(cause, err)
			}
		}
		kind := coreinvocation.ClassifyFailure(cause)
		if kind == coreinvocation.FailureFailed || kind == coreinvocation.FailureNotExecuted {
			return cause
		}
		return errors.Join(cause, o.session.stopModelProcess(ctx, invocation.process))
	}
	return errors.Join(cause, projectionErr)
}

func (o *observedInteractionModel) settleFailedCall(ctx context.Context, invocation modelCallSource, callID string, observation runs.ModelObservation, latency *int64) error {
	projectionCtx, cancel := o.session.lifetime.publicationContext(ctx)
	defer cancel()
	if err := o.session.flushDeltas(projectionCtx); err != nil {
		return err
	}
	source, err := o.endpoint(projectionCtx, callID)
	if err != nil {
		return err
	}
	failed := runs.ModelCallFailed{CallID: callID, Endpoint: source, Observation: observation, FirstOutputLatencyMillis: latency}
	if source != nil {
		if err := o.session.material.observeInput(invocation, run.ModelConversation.ContextTokens(*source)); err != nil {
			return err
		}
	}
	return o.session.commitFact(
		projectionCtx,
		o.session.executorMember(invocation.process),
		failed,
	)
}

func (o *observedInteractionModel) begin(
	ctx context.Context,
	request *corechat.Request,
) (_ modelDispatch, err error) {
	if err := o.session.awaitDispatchSegment(ctx); err != nil {
		return modelDispatch{}, err
	}
	if request == nil {
		return modelDispatch{}, errors.New("execution: model request is nil")
	}
	reference, lastPrepared, err := modelPreparationReference(request.Messages)
	if err != nil {
		return modelDispatch{}, err
	}
	invocation, err := o.session.modelSource(ctx, reference, request)
	if err != nil {
		return modelDispatch{}, err
	}
	process := invocation.process
	defer func() {
		if err != nil {
			err = errors.Join(err, o.session.rememberModelFailure(process, &run.FailureError{Kind: run.FailureInternal, Err: err}))
			err = &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
		}
	}()
	callIdentity, err := modelInvocationID(invocation)
	if err != nil {
		return modelDispatch{}, err
	}
	callID := callIdentity.String()
	member := o.session.executorMember(process)
	o.session.retireToolReceiptPrefix(member.MemberID)
	late := request.Messages[lastPrepared+1:]
	if process == o.session.rootID {
		if err := o.session.commitAppliedInputs(ctx, member, request.Messages[:lastPrepared+1], late); err != nil {
			return modelDispatch{}, err
		}
	}
	if err := o.session.commitFact(ctx, member, runs.ModelCallStarted{CallID: callID, Purpose: run.ModelConversation}); err != nil {
		return modelDispatch{}, fmt.Errorf("execution: commit model call start: %w", err)
	}
	return modelDispatch{source: invocation, callID: callID, lateMessages: late}, nil
}

func (o *observedInteractionModel) complete(
	ctx context.Context,
	invocation modelCallSource,
	callID string,
	response *corechat.Response,
	firstOutputLatencyMillis *int64,
) error {
	// Agent owns Delta validation, ordering, buffering, and listener observation. Wait on its
	// ordering barrier before committing the authoritative full response so an
	// accepted stream increment can never reopen an Item after completion.
	projectionCtx, cancel := o.session.lifetime.publicationContext(ctx)
	defer cancel()
	if err := o.session.flushDeltas(projectionCtx); err != nil {
		return err
	}
	source, err := o.endpoint(projectionCtx, callID)
	if err != nil {
		return err
	}
	if source == nil {
		return errors.New("execution: completed model operation has no known physical endpoint evidence")
	}
	if err := o.session.material.observeInput(invocation, run.ModelConversation.ContextTokens(*source)); err != nil {
		return err
	}
	fact := runs.ModelCallCompleted{Endpoint: *source, FirstOutputLatencyMillis: firstOutputLatencyMillis, Message: response.Output.Message}
	if err := o.session.commitFact(
		projectionCtx, o.session.executorMember(invocation.process), fact,
	); err != nil {
		return err
	}
	if response.Output.Message != nil {
		return o.session.registerDelegateCalls(invocation, response.Output.Message)
	}
	return nil
}

func newObservedInteractionModel(
	model corechat.Model,
	streamer corechat.Streamer,
	session *interactionSession,
) (*observedInteractionModel, error) {
	if lo.IsNil(model) {
		return nil, errors.New("execution: Interaction model is required")
	}
	return &observedInteractionModel{model: model, streamer: streamer, session: session}, nil
}

func (o *observedInteractionModel) Streams() bool { return !lo.IsNil(o.streamer) }

func hasModelOutput(delta *corechat.ResponseDelta) bool {
	for _, part := range delta.Parts {
		switch part.Kind {
		case corechat.PartDeltaText, corechat.PartDeltaRefusal, corechat.PartDeltaMedia, corechat.PartDeltaToolCall:
			return true
		case corechat.PartDeltaReasoning:
			if part.Text != "" {
				return true
			}
		}
	}
	return false
}
