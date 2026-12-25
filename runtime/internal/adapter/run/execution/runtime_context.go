package execution

import (
	"strings"

	corechat "github.com/Tangerg/scope/core/chat"
)

type RuntimeContextKind string

const (
	RuntimeContextDeferredTools  RuntimeContextKind = "deferred-tools"
	RuntimeContextRetainedShells RuntimeContextKind = "retained-shells"
	RuntimeContextSessionGoal    RuntimeContextKind = "session-goal"
	RuntimeContextSessionPlan    RuntimeContextKind = "session-plan"
)

func RuntimeContextOpening(kind RuntimeContextKind) string {
	return `<flame-context kind="` + string(kind) + `">`
}

func FrameRuntimeContext(kind RuntimeContextKind, body string) string {
	return frameContext(RuntimeContextOpening(kind), body)
}

func framePluginContext(plugin, body string) string {
	return frameContext(`<flame-context source="`+plugin+`">`, body)
}

// The text inside a block must not end it: what follows would read as the
// user's own words.
var quotedContextTags = strings.NewReplacer("<flame-context", "&lt;flame-context", "</flame-context", "&lt;/flame-context")

func frameContext(opening, body string) string {
	return opening + "\n" + quotedContextTags.Replace(body) + "\n</flame-context>"
}

// Per-call text follows the conversation so providers cannot hoist it into
// the cached instruction prefix. Scope reserves metadata for replay state.
func runtimeContextMessage(kind RuntimeContextKind, body string) corechat.Message {
	return corechat.NewUserMessage(corechat.NewTextPart(FrameRuntimeContext(kind, body)))
}
