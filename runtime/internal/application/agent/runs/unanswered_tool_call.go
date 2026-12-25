package runs

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

// unansweredToolCall is the end of a started call that its Run left without a
// result. Only a Tool without effects is known to have changed nothing. A call
// without a reason of its own was cut off by what ended its Run.
func unansweredToolCall(ending run.Ending, effect toolcontract.Effect, reason string) tool.Failure {
	if effect == toolcontract.EffectSafe {
		return tool.Failure{Kind: tool.FailureCanceled}
	}
	if lost, ok := ending.(run.Lost); ok && reason == "" {
		reason = lost.Loss.Detail
	}
	return tool.Failure{Kind: tool.FailureUnknown, Detail: reason}
}

// unansweredReply tells the model how a call without a result ended.
func unansweredReply(ending run.Ending, failure tool.Failure) string {
	if failure.Kind == tool.FailureUnknown {
		return withReason("tool call may have taken effect, but its result is unknown", failure.Detail)
	}
	switch ending := ending.(type) {
	case run.Canceled:
		return withReason("tool call canceled before completion", ending.Detail)
	case run.TimedOut:
		return "tool call did not complete before the run timed out"
	case run.Failed:
		return "tool call did not complete because the run failed"
	case run.Lost:
		return "tool call did not complete because the run was lost"
	default:
		return "tool call ended without a result before the run finished"
	}
}

func withReason(reply, reason string) string {
	if reason == "" {
		return reply
	}
	return reply + ": " + reason
}
