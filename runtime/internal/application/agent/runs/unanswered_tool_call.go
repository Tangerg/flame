package runs

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

// UnansweredToolCall says how a Tool call ended that the end of its Run left
// without a result. The transcript and the model read the same reason.
func UnansweredToolCall(ending run.Ending) tool.Failure {
	stopped := tool.Failure{Kind: tool.FailureCanceled}
	switch ending := ending.(type) {
	case run.Canceled:
		stopped.Detail = "tool call canceled before completion"
		if ending.Detail != "" {
			stopped.Detail += ": " + ending.Detail
		}
	case run.TimedOut:
		stopped.Detail = "tool call did not complete before the run timed out"
	case run.Failed:
		stopped.Detail = "tool call did not complete because the run failed"
	case run.Lost:
		return tool.Failure{Kind: tool.FailureExecution, Detail: lostToolResult(ending.Loss.Reason)}
	default:
		stopped.Detail = "tool call ended without a result before the run finished"
	}
	return stopped
}

func lostToolResult(reason run.LossReason) string {
	switch reason {
	case run.LossRestart, run.LossUnresolvedEffects, run.LossUnresolvedModelCall:
		return "tool call may have taken effect, but its run was lost before it returned a result"
	default:
		return "tool call did not complete because its run could not be resumed"
	}
}
