package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func presentRunStatus(status run.State) protocol.RunStatus {
	switch status {
	case run.Running:
		return protocol.RunStatusRunning
	case run.Waiting:
		return protocol.RunStatusWaiting
	case run.Finished:
		return protocol.RunStatusFinished
	default:
		panic("delivery: unknown run status")
	}
}

func cancelAdmission(record operation.CommandEvidence) (*protocol.Cancellation, error) {
	target := record.CancelTarget
	id := target.ID().String()
	if target.State().IsTerminal() {
		return &protocol.Cancellation{RunID: id, State: protocol.CancellationAlreadyEnded, Outcome: new(presentOutcome(target))}, nil
	}
	return &protocol.Cancellation{RunID: id, State: protocol.CancellationRequested}, nil
}

func presentOutcome(r run.Run) protocol.Outcome {
	ending, terminal := r.Ending()
	if !terminal {
		panic("delivery: terminal run has no outcome")
	}
	return presentEnding(ending)
}
func presentEnding(ending run.Ending) protocol.Outcome {
	var outcome protocol.Outcome
	switch ending := ending.(type) {
	case run.Completed:
		outcome.Kind = runoutcome.Completed
	case run.Canceled:
		outcome.Kind, outcome.Detail = runoutcome.Canceled, ending.Detail
	case run.TimedOut:
		outcome.Kind = runoutcome.TimedOut
	case run.Failed:
		outcome.Kind, outcome.Problem = runoutcome.Failed, presentRunFailure(ending.Failure)
	case run.Lost:
		outcome.Kind, outcome.LossReason, outcome.Detail = runoutcome.Lost, lossReasons.mustWire(ending.Loss.Reason), ending.Loss.Detail
	default:
		panic("delivery: unknown run ending")
	}
	return outcome
}

var lossReasons = wireVocabulary[run.LossReason, protocol.LossReason]{
	{run.LossRestart, protocol.LossRestart},
	{run.LossIsolatedWorkspace, protocol.LossIsolatedWorkspace},
	{run.LossWorkspaceUnavailable, protocol.LossWorkspaceUnavailable},
	{run.LossOtherBuild, protocol.LossOtherBuild},
	{run.LossWaitingStateUnavailable, protocol.LossWaitingStateUnavailable},
	{run.LossConfigurationChanged, protocol.LossConfigurationChanged},
	{run.LossUnresolvedEffects, protocol.LossUnresolvedEffects},
	{run.LossUnresolvedModelCall, protocol.LossUnresolvedModelCall},
}

var runFailureKinds = wireVocabulary[run.FailureKind, string]{
	{run.FailureInternal, protocol.ProblemInternalError},
	{run.FailureAgentStuck, protocol.ProblemAgentStuck},
	{run.FailureRateLimited, protocol.ProblemRateLimited},
	{run.FailureInvalidCredentials, protocol.ProblemInvalidCredentials},
	{run.FailureInsufficientBalance, protocol.ProblemInsufficientBalance},
	{run.FailureTimeout, protocol.ProblemTimeout},
	{run.FailureModelUnavailable, protocol.ProblemModelUnavailable},
	{run.FailureProviderUnavailable, protocol.ProblemProviderUnavailable},
	{run.FailureProviderRejected, protocol.ProblemProviderRejected},
	{run.FailureReplyInterrupted, protocol.ProblemReplyInterrupted},
	{run.FailureModelCallLimit, protocol.ProblemModelCallLimit},
	{run.FailureModelInputTooLarge, protocol.ProblemModelInputTooLarge},
	{run.FailureIncompleteOutput, protocol.ProblemIncompleteOutput},
}

var toolFailureKinds = wireVocabulary[tool.FailureKind, string]{
	{tool.FailureRejected, protocol.ProblemToolRejected},
	{tool.FailureExecution, protocol.ProblemToolFailed},
	{tool.FailureChildRunCanceled, protocol.ProblemChildRunCanceled},
	{tool.FailureCanceled, protocol.ProblemToolCanceled},
	{tool.FailureUnknown, protocol.ProblemOutcomeUnknown},
}

func presentToolFailure(failure tool.Failure) *protocol.FailureData {
	return &protocol.FailureData{Code: toolFailureKinds.mustWire(failure.Kind), Message: failure.Detail, Recovery: protocol.RecoverReview}
}

func presentRunFailure(problem run.Failure) *protocol.FailureData {
	failure := &protocol.FailureData{
		Code: runFailureKinds.mustWire(problem.Kind), Message: problem.Detail, Recovery: protocol.RecoverReview,
		RetryAfterMS: int64(problem.RetryAfterSeconds()) * 1000,
	}
	switch {
	case problem.Kind == run.FailureInvalidCredentials:
		failure.Recovery = protocol.RecoverReauthorize
	case failure.RetryAfterMS > 0:
		failure.Recovery = protocol.RecoverWait
	}
	return failure
}
