package delivery

import (
	"cmp"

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

func presentCancellation(target rundomain.Run) *protocol.Cancellation {
	id := target.ID().String()
	if target.State().IsTerminal() {
		return &protocol.Cancellation{RunID: id, State: protocol.CancellationAlreadyEnded, Outcome: new(presentOutcome(target))}
	}
	return &protocol.Cancellation{RunID: id, State: protocol.CancellationRequested}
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
		outcome.Problem = &protocol.FailureData{Code: protocol.ProblemTimeout, Message: cmp.Or(ending.Detail, "the run timed out"), Recovery: protocol.RecoverReview}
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
	{rundomain.FailureProviderUnavailable, protocol.ProblemProviderUnavailable},
	{rundomain.FailureProviderRejected, protocol.ProblemProviderRejected},
	{rundomain.FailureReplyInterrupted, protocol.ProblemReplyInterrupted},
	{rundomain.FailureModelCallLimit, protocol.ProblemModelCallLimit},
	{rundomain.FailureIncompleteOutput, protocol.ProblemIncompleteOutput},
}

var toolFailureKinds = wireVocabulary[tool.FailureKind, string]{
	{tool.FailureInternal, protocol.ProblemInternalError},
	{tool.FailureRejected, protocol.ProblemToolRejected},
	{tool.FailureExecution, protocol.ProblemToolFailed},
	{tool.FailureChildRunCanceled, protocol.ProblemChildRunCanceled},
	{tool.FailureCanceled, protocol.ProblemToolCanceled},
	{tool.FailureUnknown, protocol.ProblemOutcomeUnknown},
}

func presentToolFailure(failure tool.Failure) *protocol.FailureData {
	code := toolFailureKinds.mustWire(failure.Kind)
	recovery := protocol.RecoverReview
	if failure.Kind == tool.FailureUnknown {
		recovery = protocol.RecoverLookup
	}
	return &protocol.FailureData{Code: code, Message: cmp.Or(failure.Detail, code), Recovery: recovery}
}

func presentRunFailure(problem rundomain.Failure) *protocol.FailureData {
	failure := &protocol.FailureData{
		Code: runFailureKinds.mustWire(problem.Kind), Message: cmp.Or(problem.Detail, runFailureKinds.mustWire(problem.Kind)), Recovery: protocol.RecoverReview,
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
