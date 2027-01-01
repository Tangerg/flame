package execution

import (
	"strings"

	"github.com/Tangerg/scope/core/chat"
)

type RuntimeContextKind string

const (
	RuntimeContextCallBudget     RuntimeContextKind = "call-budget"
	RuntimeContextDeferredTools  RuntimeContextKind = "deferred-tools"
	RuntimeContextRetainedShells RuntimeContextKind = "retained-shells"
	RuntimeContextSessionGoal    RuntimeContextKind = "session-goal"
	RuntimeContextSessionPlan    RuntimeContextKind = "session-plan"
)

const (
	runtimeContextTag = `<flame-context kind="`
	pluginContextTag  = `<flame-context source="`
	hookContextTag    = "<hook-context>"
)

func RuntimeContextOpening(kind RuntimeContextKind) string {
	return runtimeContextTag + string(kind) + `">`
}

func framePluginContext(plugin, body string) string {
	return frameContext(pluginContextTag+plugin+`">`, body)
}

func frameHookContext(body string) string {
	return hookContextTag + "\n" + body + "\n</hook-context>"
}

// isAddedContext reports whether a part of a user message came from a plugin or
// a hook.
func isAddedContext(text string) bool {
	return strings.HasPrefix(text, pluginContextTag) || strings.HasPrefix(text, hookContextTag)
}

// The text inside a block must not end it: what follows would read as the
// user's own words.
var quotedContextTags = strings.NewReplacer("<flame-context", "&lt;flame-context", "</flame-context", "&lt;/flame-context")

func frameContext(opening, body string) string {
	return opening + "\n" + quotedContextTags.Replace(body) + "\n</flame-context>"
}

// Per-call text follows the conversation so providers cannot hoist it into
// the cached instruction prefix. Scope reserves metadata for replay state.
func runtimeContextMessage(kind RuntimeContextKind, body string) chat.Message {
	return chat.NewUserMessage(chat.NewTextPart(frameContext(RuntimeContextOpening(kind), body)))
}
