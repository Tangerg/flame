package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func presentRunStatus(status rundomain.State) protocol.RunStatus {
	switch status {
	case rundomain.Running:
		return protocol.RunStatusRunning
	case rundomain.Waiting:
		return protocol.RunStatusWaiting
	case rundomain.Finished:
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

func presentOutcome(run rundomain.Run) protocol.Outcome {
	ending, terminal := run.Ending()
	if !terminal {
		panic("delivery: terminal run has no outcome")
	}
	return presentEnding(ending)
}
func presentEnding(ending rundomain.Ending) protocol.Outcome {
	var outcome protocol.Outcome
	switch ending := ending.(type) {
	case rundomain.Completed:
		outcome.Kind = runoutcome.Completed
	case rundomain.Canceled:
		outcome.Kind, outcome.Detail = runoutcome.Canceled, ending.Detail
	case rundomain.TimedOut:
		outcome.Kind = runoutcome.TimedOut
	case rundomain.Failed:
		outcome.Kind, outcome.Problem = runoutcome.Failed, presentRunFailure(ending.Failure)
	case rundomain.Lost:
		outcome.Kind, outcome.LossReason, outcome.Detail = runoutcome.Lost, lossReasons.mustWire(ending.Loss.Reason), ending.Loss.Detail
	default:
		panic("delivery: unknown run ending")
	}
	return outcome
}

var lossReasons = wireVocabulary[rundomain.LossReason, protocol.LossReason]{
	{rundomain.LossRestart, protocol.LossRestart},
	{rundomain.LossIsolatedWorkspace, protocol.LossIsolatedWorkspace},
	{rundomain.LossWorkspaceUnavailable, protocol.LossWorkspaceUnavailable},
	{rundomain.LossOtherBuild, protocol.LossOtherBuild},
	{rundomain.LossWaitingStateUnavailable, protocol.LossWaitingStateUnavailable},
	{rundomain.LossConfigurationChanged, protocol.LossConfigurationChanged},
	{rundomain.LossUnresolvedEffects, protocol.LossUnresolvedEffects},
	{rundomain.LossUnresolvedModelCall, protocol.LossUnresolvedModelCall},
}

var runFailureKinds = wireVocabulary[rundomain.FailureKind, string]{
	{rundomain.FailureInternal, protocol.ProblemInternalError},
	{rundomain.FailureAgentStuck, protocol.ProblemAgentStuck},
	{rundomain.FailureRateLimited, protocol.ProblemRateLimited},
	{rundomain.FailureInvalidCredentials, protocol.ProblemInvalidCredentials},
	{rundomain.FailureInsufficientBalance, protocol.ProblemInsufficientBalance},
	{rundomain.FailureTimeout, protocol.ProblemTimeout},
	{rundomain.FailureModelUnavailable, protocol.ProblemModelUnavailable},
	{rundomain.FailureProviderUnavailable, protocol.ProblemProviderUnavailable},
	{rundomain.FailureProviderRejected, protocol.ProblemProviderRejected},
	{rundomain.FailureReplyInterrupted, protocol.ProblemReplyInterrupted},
	{rundomain.FailureModelCallLimit, protocol.ProblemModelCallLimit},
	{rundomain.FailureModelInputTooLarge, protocol.ProblemModelInputTooLarge},
	{rundomain.FailureIncompleteOutput, protocol.ProblemIncompleteOutput},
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

func presentRunFailure(problem rundomain.Failure) *protocol.FailureData {
	failure := &protocol.FailureData{
		Code: runFailureKinds.mustWire(problem.Kind), Message: problem.Detail, Recovery: protocol.RecoverReview,
		RetryAfterMS: int64(problem.RetryAfterSeconds()) * 1000,
	}
	switch {
	case problem.Kind == rundomain.FailureInvalidCredentials:
		failure.Recovery = protocol.RecoverReauthorize
	case failure.RetryAfterMS > 0:
		failure.Recovery = protocol.RecoverWait
	}
	return failure
}
