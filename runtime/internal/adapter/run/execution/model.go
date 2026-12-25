package execution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	scoperun "github.com/Tangerg/scope/agent/run"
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
	source          modelCallSource
	callID          string
	member          runs.ExecutorMember
	estimatedTokens int
}

// modelCallContext carries the identity of a model call and the Run it belongs to.
func (i *interactionSession) modelCallContext(ctx context.Context, source modelCallSource, id string) (context.Context, error) {
	runID, err := i.memberRun(source.effect.Process)
	if err != nil {
		return nil, err
	}
	return framecall.WithInvocation(executionctx.WithRun(ctx, runID), framecall.Invocation{
		ID: id, Origin: extension.Automatic,
		Parent: callerID("effect", source.effect.String()),
		Target: framecall.Target{Scope: extension.ScopeCall, Reference: id},
	})
}

func (o *observedInteractionModel) admit(ctx context.Context, sent *corechat.Request) (context.Context, modelDispatch, error) {
	dispatch, err := o.begin(ctx)
	if err != nil {
		return nil, modelDispatch{}, err
	}
	calling, err := o.session.modelCallContext(ctx, dispatch.source, dispatch.callID)
	if err == nil {
		err = o.session.selectedChat.AdmitInput(sent)
	}
	if err != nil {
		failure := &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
		return nil, modelDispatch{}, o.finishFailedCall(ctx, dispatch, runs.ModelObservation{}, failure)
	}
	return calling, dispatch, nil
}

func (o *observedInteractionModel) Call(
	ctx context.Context,
	sent *corechat.Request,
) (*corechat.Response, error) {
	ctx, dispatch, err := o.admit(ctx, sent)
	if err != nil {
		return nil, err
	}
	response, err := o.model.Call(ctx, sent)
	if response == nil {
		err = cmp.Or(err, errors.New("execution: model returned no response"))
		return nil, o.finishFailedCall(ctx, dispatch, runs.ModelObservation{}, err)
	}
	if invalid := response.Validate(); invalid != nil {
		return response, o.finishFailedCall(ctx, dispatch, runs.ModelObservation{}, errors.Join(err, invalid))
	}
	if err != nil {
		var shown runs.ModelObservation
		if response.Message != nil {
			shown = runs.ObserveModelOutput(slices.Values(response.Message.Parts))
		}
		return response, o.finishFailedCall(ctx, dispatch, shown, err)
	}
	return response, o.complete(ctx, dispatch, response)
}

func (o *observedInteractionModel) Stream(
	ctx context.Context,
	sent *corechat.Request,
) iter.Seq2[*corechat.ResponseDelta, error] {
	return func(yield func(*corechat.ResponseDelta, error) bool) {
		callCtx, dispatch, err := o.admit(ctx, sent)
		if err != nil {
			yield(nil, err)
			return
		}
		var answer corechat.ResponseAccumulator
		sequence := o.streamer.Stream(callCtx, sent)
		if sequence == nil {
			yield(nil, o.finishFailedCall(callCtx, dispatch, runs.ModelObservation{},
				errors.New("execution: model streamer returned a nil sequence")))
			return
		}
		var failure error
		var stopped bool
		for chunk, streamErr := range sequence {
			if streamErr == nil {
				streamErr = answer.Add(chunk)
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
		// Every early exit unwinds the physical stream first, so its record is
		// settled before the Run can end.
		if stopped {
			// Yielding again would violate the stream.
			if err := o.settleFailedCall(callCtx, dispatch, runs.ObserveModelOutput(answer.Parts())); err != nil {
				slog.ErrorContext(callCtx, "execution: abandoned model stream was not settled", telemetry.Error(err))
			}
			return
		}
		response, err := answer.Response()
		if failure = cmp.Or(failure, err); failure != nil {
			yield(nil, o.finishFailedCall(callCtx, dispatch, runs.ObserveModelOutput(answer.Parts()), failure))
			return
		}
		if err := o.complete(callCtx, dispatch, response); err != nil {
			yield(nil, err)
		}
	}
}

// finishFailedCall ends the call for its Run. Its record stays unknown when the
// reply was lost, but the conversation has no answer either way.
func (o *observedInteractionModel) finishFailedCall(
	ctx context.Context,
	dispatch modelDispatch,
	observation runs.ModelObservation,
	cause error,
) error {
	if err := o.settleFailedCall(ctx, dispatch, observation); err != nil {
		return errors.Join(cause, err)
	}
	if ctx.Err() == nil {
		if err := o.session.rememberModelFailure(dispatch.source.effect.Process, cause); err != nil {
			return errors.Join(cause, err)
		}
	}
	if coreinvocation.ClassifyFailure(cause) == coreinvocation.FailureUnknown {
		return &coreinvocation.Failure{Kind: coreinvocation.FailureFailed, Cause: cause}
	}
	return cause
}

func (o *observedInteractionModel) settleFailedCall(ctx context.Context, dispatch modelDispatch, observation runs.ModelObservation) error {
	projectionCtx, cancel := o.session.lifetime.publicationContext(ctx)
	defer cancel()
	if err := o.session.flushDeltas(projectionCtx); err != nil {
		return err
	}
	return o.session.commitFact(projectionCtx, dispatch.member, runs.ModelCallFailed{CallID: dispatch.callID, Observation: observation})
}

func (o *observedInteractionModel) begin(
	ctx context.Context,
) (_ modelDispatch, err error) {
	if err := o.session.awaitDispatchSegment(ctx); err != nil {
		return modelDispatch{}, err
	}
	invocation, dispatched, err := dispatchedModelCall(ctx)
	if err != nil {
		return modelDispatch{}, err
	}
	process := invocation.effect.Process
	defer func() {
		if err != nil {
			err = errors.Join(err, o.session.rememberModelFailure(process, &run.FailureError{Kind: run.FailureInternal, Err: err}))
			err = &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
		}
	}()
	prepared, err := decodePreparedAnnotation(dispatched.Intent())
	if err != nil {
		return modelDispatch{}, err
	}
	callID, err := modelInvocationID(invocation)
	if err != nil {
		return modelDispatch{}, err
	}
	member := o.session.executorMember(process)
	// Scope can supersede preparation when new steering arrives. Only the
	// dispatched model call adopts the compaction prepared for its input.
	if prepared.Compaction != nil {
		boundary, err := prepared.Compaction.fact()
		if err != nil {
			return modelDispatch{}, err
		}
		if err := o.session.commitFact(ctx, member, boundary); err != nil {
			return modelDispatch{}, fmt.Errorf("execution: commit prepared context compaction: %w", err)
		}
	}
	o.session.retireToolReceiptPrefix(member.MemberID)
	started := runs.ModelCallStarted{CallID: callID.String()}
	var applied []scoperun.SignalID
	if process == o.session.rootID {
		started.Opening = invocation.sequence == 1
		started.Inputs, applied = o.session.state.queuedInputs(dispatched.Steers())
	}
	if err := o.session.commitFact(ctx, member, started); err != nil {
		return modelDispatch{}, fmt.Errorf("execution: commit model call start: %w", err)
	}
	o.session.state.removePendingInputs(applied...)
	return modelDispatch{source: invocation, callID: started.CallID, member: member, estimatedTokens: prepared.EstimatedTokens}, nil
}

func (o *observedInteractionModel) complete(ctx context.Context, dispatch modelDispatch, response *corechat.Response) error {
	// Agent owns Delta validation, ordering, buffering, and listener observation. Wait on its
	// ordering barrier before committing the authoritative full response so an
	// accepted stream increment can never reopen an Item after completion.
	projectionCtx, cancel := o.session.lifetime.publicationContext(ctx)
	defer cancel()
	if err := o.session.flushDeltas(projectionCtx); err != nil {
		return err
	}
	if metadata := response.Metadata; metadata != nil && metadata.Usage != nil {
		if err := o.session.calibrations.observe(dispatch.source.effect.Process, dispatch.estimatedTokens, metadata.Usage.InputTokens); err != nil {
			return err
		}
	}
	fact := runs.ModelCallCompleted{CallID: dispatch.callID, Message: response.Message}
	if err := o.session.commitFact(projectionCtx, dispatch.member, fact); err != nil {
		return err
	}
	if response.Message != nil {
		return o.session.registerDelegateCalls(dispatch.source, response.Message)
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
