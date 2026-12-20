package execution

import corechat "github.com/Tangerg/scope/core/chat"

type RuntimeContextKind string

const (
	RuntimeContextDeferredTools  RuntimeContextKind = "deferred-tools"
	runtimeContextRecalledMemory RuntimeContextKind = "recalled-memory"
	RuntimeContextRetainedShells RuntimeContextKind = "retained-shells"
	RuntimeContextSessionGoal    RuntimeContextKind = "session-goal"
	RuntimeContextSessionPlan    RuntimeContextKind = "session-plan"
)

func RuntimeContextOpening(kind RuntimeContextKind) string {
	return `<flame-context kind="` + string(kind) + `">`
}

func FrameRuntimeContext(kind RuntimeContextKind, body string) string {
	return RuntimeContextOpening(kind) + "\n" + body + "\n</flame-context>"
}

// Per-call text follows the conversation so providers cannot hoist it into
// the cached instruction prefix. Scope reserves metadata for replay state.
func runtimeContextMessage(kind RuntimeContextKind, body string) corechat.Message {
	return corechat.NewUserMessage(corechat.NewTextPart(FrameRuntimeContext(kind, body)))
}
