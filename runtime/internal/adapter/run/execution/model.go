package execution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

type modelDispatch struct {
	stream   chat.Streamer
	source   modelCallSource
	callID   string
	memberID scoperun.ProcessID

	// A preview has one append-only text channel. Other blocks can
	// interleave and are delivered with the complete message.
	firstBlock *int
}

func (d *modelDispatch) preview(part chat.PartDelta) runs.ExecutorEvent {
	event := runs.ExecutorEvent{MemberID: d.memberID}
	switch part.Kind {
	case chat.PartDeltaText, chat.PartDeltaRefusal, chat.PartDeltaMedia:
		if d.firstBlock == nil {
			d.firstBlock = new(part.Index)
		}
		if part.Index == *d.firstBlock && part.Kind != chat.PartDeltaMedia && part.Text != "" {
			event.Payload = runs.MessageDelta{Text: part.Text}
		}
	case chat.PartDeltaReasoning:
		if part.Text != "" {
			event.Payload = runs.ReasoningDelta{Text: part.Text}
		}
	}
	return event
}

// modelCallContext carries the identity of a model call and the Run it belongs to.
func (i *interactionSession) modelCallContext(ctx context.Context, source modelCallSource, id string) (context.Context, error) {
	_, runID := i.state.member(source.effect.Process)
	if runID.IsZero() {
		return nil, fmt.Errorf("execution: model process %s has no product owner", source.effect.Process)
	}
	return framecall.WithInvocation(executionctx.WithRun(ctx, runID), framecall.Invocation{
		ID: id, Origin: extension.Automatic,
		Parent: callerID("effect", source.effect.String()),
		Target: framecall.Target{Scope: extension.ScopeCall, Reference: id},
	})
}

func (i *interactionModel) admit(ctx context.Context) (context.Context, modelDispatch, error) {
	dispatch, err := i.begin(ctx)
	if err != nil {
		return nil, modelDispatch{}, err
	}
	calling, err := i.session.modelCallContext(ctx, dispatch.source, dispatch.callID)
	if err != nil {
		failure := &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
		return nil, modelDispatch{}, i.finishFailedCall(ctx, dispatch, runs.ModelObservation{}, failure)
	}
	return calling, dispatch, nil
}

func (i *interactionModel) Stream(
	ctx context.Context,
	sent *chat.Request,
) iter.Seq2[*chat.ResponseDelta, error] {
	return func(yield func(*chat.ResponseDelta, error) bool) {
		callCtx, dispatch, err := i.admit(ctx)
		if err != nil {
			yield(nil, err)
			return
		}
		var answer chat.ResponseAccumulator
		sequence := dispatch.stream.Stream(callCtx, sent)
		if sequence == nil {
			yield(nil, i.finishFailedCall(callCtx, dispatch, runs.ModelObservation{},
				errors.New("execution: model streamer returned a nil sequence")))
			return
		}
		var failure error
		var stopped bool
	stream:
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
			// The agent has admitted this delta. Publish in order on the same
			// queue as completion. The optional Delta listener can skip chunks,
			// which would make later bytes appear at the wrong preview offset.
			for _, part := range chunk.Parts {
				event := dispatch.preview(part)
				if event.Payload == nil {
					continue
				}
				failure = i.session.lifetime.publish(callCtx, event)
				if failure != nil {
					break stream
				}
			}
		}
		// Every early exit unwinds the physical stream first, so its record is
		// settled before the Run can end.
		if stopped {
			// Yielding again would violate the stream.
			if err := i.settleFailedCall(callCtx, dispatch, runs.ObserveModelOutput(answer.Parts())); err != nil {
				slog.ErrorContext(callCtx, "execution: abandoned model stream was not settled", telemetry.Error(err))
			}
			return
		}
		response, err := answer.Response()
		if failure = cmp.Or(failure, err); failure != nil {
			yield(nil, i.finishFailedCall(callCtx, dispatch, runs.ObserveModelOutput(answer.Parts()), failure))
			return
		}
		if err := i.complete(callCtx, dispatch, response); err != nil {
			yield(nil, err)
		}
	}
}

// finishFailedCall ends the call for its Run. Its record stays unknown when the
// reply was lost, but the conversation has no answer either way.
func (i *interactionModel) finishFailedCall(
	ctx context.Context,
	dispatch modelDispatch,
	observation runs.ModelObservation,
	cause error,
) error {
	if err := i.settleFailedCall(ctx, dispatch, observation); err != nil {
		return errors.Join(cause, err)
	}
	if ctx.Err() == nil {
		if err := i.session.rememberModelFailure(dispatch.source.effect.Process, cause); err != nil {
			return errors.Join(cause, err)
		}
	}
	if coreinvocation.ClassifyFailure(cause) == coreinvocation.FailureUnknown {
		return &coreinvocation.Failure{Kind: coreinvocation.FailureFailed, Cause: cause}
	}
	return cause
}

func (i *interactionModel) settleFailedCall(ctx context.Context, dispatch modelDispatch, observation runs.ModelObservation) error {
	projectionCtx, cancel := i.session.lifetime.publicationContext(ctx)
	defer cancel()
	return i.session.commitFact(projectionCtx, dispatch.memberID, runs.ModelCallFailed{CallID: dispatch.callID, Observation: observation})
}

func (i *interactionModel) begin(
	ctx context.Context,
) (_ modelDispatch, err error) {
	if err := i.session.awaitDispatchSegment(ctx); err != nil {
		return modelDispatch{}, err
	}
	invocation, dispatched, err := dispatchedModelCall(ctx)
	if err != nil {
		return modelDispatch{}, err
	}
	process := invocation.effect.Process
	defer func() {
		if err != nil {
			err = errors.Join(err, i.session.rememberModelFailure(process, err))
			err = &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
		}
	}()
	prepared, err := decodePreparedAnnotation(dispatched.Intent())
	if err != nil {
		return modelDispatch{}, err
	}
	selected, err := i.session.resolveChat(ctx)
	if err != nil {
		return modelDispatch{}, err
	}
	if selected.Source() != prepared.Source {
		return modelDispatch{}, modeladapter.SelectionFailure(selected.Selection(), models.ErrProviderChanged)
	}
	callID, err := modelInvocationID(invocation)
	if err != nil {
		return modelDispatch{}, err
	}
	memberID, runID := i.session.state.member(process)
	if runID.IsZero() {
		return modelDispatch{}, fmt.Errorf("execution: model process %s has no product owner", process)
	}
	// Scope can supersede preparation when new steering arrives. Only the
	// dispatched model call adopts the compaction prepared for its input.
	if prepared.Compaction != nil {
		boundary := runs.CompactionBoundary{Compaction: *prepared.Compaction}
		if err := i.session.commitFact(ctx, memberID, boundary); err != nil {
			return modelDispatch{}, fmt.Errorf("execution: commit prepared context compaction: %w", err)
		}
	}
	started := runs.ModelCallStarted{CallID: callID.String()}
	if process == i.session.rootID {
		started.Opening = invocation.sequence == 1
		started.Inputs, err = i.session.dispatchInputs(ctx, dispatched.Steers())
		if err != nil {
			return modelDispatch{}, err
		}
	}
	// The next model takes over the tool results. Recovery must no longer
	// attribute a later interruption to a receipt from the preceding round.
	if i.session.retireToolReceiptPrefix(process) {
		checkpoint, err := i.session.dispatchCheckpoint(ctx)
		if err != nil {
			return modelDispatch{}, err
		}
		started.Context = &checkpoint
	}
	admission, err := i.session.publishFact(ctx, memberID, started)
	if err != nil {
		return modelDispatch{}, fmt.Errorf("execution: commit model call start: %w", err)
	}
	dispatch := modelDispatch{
		source: invocation, callID: started.CallID, memberID: memberID,
		stream: i.session.callComposition.Bind(selected.Streamer(), i.session.composition.Observers),
	}
	if err := admission.AwaitDispatch(ctx); err != nil {
		return modelDispatch{}, errors.Join(err, i.settleFailedCall(ctx, dispatch, runs.ModelObservation{}))
	}
	return dispatch, nil
}

func (i *interactionModel) complete(ctx context.Context, dispatch modelDispatch, response *chat.Response) error {
	projectionCtx, cancel := i.session.lifetime.publicationContext(ctx)
	defer cancel()
	fact := runs.ModelCallCompleted{CallID: dispatch.callID, Message: response.Message}
	if err := i.session.commitFact(projectionCtx, dispatch.memberID, fact); err != nil {
		return err
	}
	if response.Message != nil {
		return i.session.registerDelegateCalls(dispatch.source, response.Message)
	}
	return nil
}
