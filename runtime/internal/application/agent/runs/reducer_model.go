package runs

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	corechat "github.com/Tangerg/scope/core/chat"
)

type modelCall struct {
	startedAt time.Time
	purpose   run.ModelCallPurpose
}

func (r *reducer) startModelCall(started ModelCallStarted) (reduction, error) {
	if err := started.Requested.ValidateExact(); err != nil {
		return reduction{}, fmt.Errorf("%w: model selection: %w", errExecutorContract, err)
	}
	if err := started.Purpose.Validate(); err != nil {
		return reduction{}, fmt.Errorf("%w: %w", errExecutorContract, err)
	}
	if err := ValidateInvocation(started.CallID); err != nil {
		return reduction{}, fmt.Errorf("%w: model call start: %w", errExecutorContract, err)
	}
	if _, duplicate := r.modelCalls[started.CallID]; duplicate {
		return reduction{}, fmt.Errorf("%w: model call %q started more than once", errExecutorContract, started.CallID)
	}
	startedAt := r.now()
	r.modelCalls[started.CallID] = modelCall{startedAt: startedAt, purpose: started.Purpose}
	if started.Purpose == run.ModelConversation {
		r.modelBoundaryClosed = false
	}
	out := r.durable()
	out.commit.ModelInvocations = []ModelInvocationCommit{{
		CallID: started.CallID, Requested: started.Requested, SegmentID: out.commit.SegmentID,
		State: modelref.InvocationStarted, Inputs: started.Inputs, Purpose: started.Purpose, StartedAt: startedAt,
	}}
	return out, nil
}

func (r *reducer) completeModelCall(completed ModelCallCompleted) (reduction, error) {
	if !completed.Endpoint.HasChatResponse() {
		return reduction{}, fmt.Errorf("%w: model completion has no captured chat response", errExecutorContract)
	}
	callID := completed.Endpoint.CallerID()
	call, started := r.modelCalls[callID]
	startedAt := call.startedAt
	if !started {
		return reduction{}, fmt.Errorf("%w: model call %q completed without a start", errExecutorContract, callID)
	}
	finishedAt := r.now()
	if finishedAt.Before(startedAt) {
		return reduction{}, fmt.Errorf(
			"%w: model call %q completion precedes its start",
			errExecutorContract,
			callID,
		)
	}
	if call.purpose == run.ModelIndependent && (completed.Message != nil || completed.FirstOutputLatencyMillis != nil) {
		return reduction{}, fmt.Errorf("%w: independent model completion carries conversation state", errExecutorContract)
	}
	delete(r.modelCalls, callID)
	out := r.durable()
	if completed.Message != nil {
		message := *completed.Message
		if err := r.completeModelMessage(&out, message); err != nil {
			return reduction{}, fmt.Errorf("%w: model call completion: %w", errExecutorContract, err)
		}
		if r.cfg.Opened.Lineage().IsRoot() {
			out.commit.ConversationMessages = []corechat.Message{message.Clone()}
		}
	}
	if call.purpose == run.ModelConversation {
		r.modelBoundaryClosed = true
		if err := r.retainIncompleteModelOutput(&out, ModelObservation{}); err != nil {
			return reduction{}, fmt.Errorf("%w: retain unsettled model output: %w", errReducerInvariant, err)
		}
	}
	if err := r.accrueModelCall(completed.Endpoint, call.purpose); err != nil {
		return reduction{}, fmt.Errorf("%w: model call usage: %w", errExecutorContract, err)
	}
	progressed, err := r.progressedRun(finishedAt)
	if err != nil {
		return reduction{}, fmt.Errorf("%w: model call progress: %w", errExecutorContract, err)
	}
	out.commit.ModelInvocations = []ModelInvocationCommit{{
		CallID: callID, SegmentID: out.commit.SegmentID,
		State: modelref.InvocationCompleted, Purpose: call.purpose, StartedAt: startedAt, FinishedAt: finishedAt,
		CompletedUsage: completed.Endpoint.ReportedUsage(), FirstOutputLatencyMillis: completed.FirstOutputLatencyMillis,
	}}
	out.commit.Run = &progressed
	return out, nil
}

func (r *reducer) failModelCall(failed ModelCallFailed) (reduction, error) {
	if err := ValidateInvocation(failed.CallID); err != nil {
		return reduction{}, fmt.Errorf("%w: model call failure: %w", errExecutorContract, err)
	}
	call, started := r.modelCalls[failed.CallID]
	if !started {
		return reduction{}, fmt.Errorf("%w: model call %q failed without a start", errExecutorContract, failed.CallID)
	}
	finishedAt := r.now()
	if finishedAt.Before(call.startedAt) {
		return reduction{}, fmt.Errorf("%w: model call %q failure precedes its start", errExecutorContract, failed.CallID)
	}
	if err := failed.validateFor(call.purpose); err != nil {
		return reduction{}, err
	}
	var response *corechat.Response
	if failed.Endpoint != nil {
		response = failed.Endpoint.Response()
	}
	out := r.durable()
	if call.purpose == run.ModelConversation {
		observed := failed.Observation
		if response != nil && response.Message != nil {
			observed = ObserveModelOutput(slices.Values(response.Message.Parts))
		}
		if err := r.retainIncompleteModelOutput(&out, observed); err != nil {
			return reduction{}, err
		}
	}
	if failed.Endpoint != nil {
		if err := r.accrueModelCall(*failed.Endpoint, call.purpose); err != nil {
			return reduction{}, err
		}
		value, err := r.progressedRun(finishedAt)
		if err != nil {
			return reduction{}, err
		}
		out.commit.Run = &value
	}

	delete(r.modelCalls, failed.CallID)
	if call.purpose == run.ModelConversation {
		r.modelBoundaryClosed = true
	}
	out.commit.ModelInvocations = []ModelInvocationCommit{{
		CallID: failed.CallID, SegmentID: out.commit.SegmentID,
		State: modelref.InvocationFailed, Purpose: call.purpose, StartedAt: call.startedAt, FinishedAt: finishedAt,
		KnownResponse: response, FirstOutputLatencyMillis: failed.FirstOutputLatencyMillis,
	}}
	return out, nil
}

func (r *reducer) accrueModelCall(endpoint modelref.EndpointObservation, purpose run.ModelCallPurpose) error {
	accrued, err := r.accrued.AccrueModelCall(endpoint)
	if err != nil {
		return err
	}
	r.accrued = accrued
	if contextTokens := purpose.ContextTokens(endpoint); contextTokens > 0 {
		r.contextTokens = contextTokens
	}
	return nil
}

func (r *reducer) closeLostModelCalls(ending run.Ending) ([]ModelInvocationCommit, error) {
	if _, lost := ending.(run.Lost); !lost {
		return nil, nil
	}
	finishedAt := r.now()
	callIDs := slices.Sorted(maps.Keys(r.modelCalls))
	invocations := make([]ModelInvocationCommit, 0, len(callIDs))
	for _, callID := range callIDs {
		call := r.modelCalls[callID]
		startedAt := call.startedAt
		if finishedAt.Before(startedAt) {
			return nil, fmt.Errorf("model call %q loss precedes its start", callID)
		}
		invocations = append(invocations, ModelInvocationCommit{
			CallID: callID, SegmentID: r.cfg.Opened.ActiveSegmentID(),
			State: modelref.InvocationUnknown, Purpose: call.purpose, StartedAt: startedAt, FinishedAt: finishedAt,
		})
	}
	clear(r.modelCalls)
	return invocations, nil
}
