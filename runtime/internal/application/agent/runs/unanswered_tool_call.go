package runs

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

// AbandonedToolCall is the end of a call that changed nothing before its Run
// ended. The transcript and the model read the same reason.
func AbandonedToolCall(ending run.Ending) tool.Failure {
	abandoned := tool.Failure{Kind: tool.FailureCanceled}
	switch ending := ending.(type) {
	case run.Canceled:
		abandoned.Detail = "tool call canceled before completion"
		if ending.Detail != "" {
			abandoned.Detail += ": " + ending.Detail
		}
	case run.TimedOut:
		abandoned.Detail = "tool call did not complete before the run timed out"
	case run.Failed:
		abandoned.Detail = "tool call did not complete because the run failed"
	case run.Lost:
		abandoned.Detail = "tool call did not complete because the run was lost"
	default:
		abandoned.Detail = "tool call ended without a result before the run finished"
	}
	return abandoned
}

// UnansweredToolCall is the end of a started call that its Run left without a
// result. Only a Tool without effects is known to have changed nothing. A call
// without a reason of its own was cut off by what ended its Run.
func UnansweredToolCall(ending run.Ending, effect toolcontract.Effect, reason string) tool.Failure {
	if effect == toolcontract.EffectSafe {
		return AbandonedToolCall(ending)
	}
	if lost, ok := ending.(run.Lost); ok && reason == "" {
		reason = lost.Loss.Detail
	}
	unknown := tool.Failure{Kind: tool.FailureUnknown, Detail: "tool call may have taken effect, but its result is unknown"}
	if reason != "" {
		unknown.Detail += ": " + reason
	}
	return unknown
}
