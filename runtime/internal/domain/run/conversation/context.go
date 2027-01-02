package conversation

import (
	"strings"

	"github.com/Tangerg/scope/core/chat"
)

type ContextKind string

const (
	CallBudget     ContextKind = "call-budget"
	DeferredTools  ContextKind = "deferred-tools"
	RetainedShells ContextKind = "retained-shells"
	SessionGoal    ContextKind = "session-goal"
	SessionPlan    ContextKind = "session-plan"
)

const (
	runtimeContextTag = `<flame-context kind="`
	pluginContextTag  = `<flame-context source="`
	hookContextTag    = "<hook-context>"
)

func (kind ContextKind) Opening() string {
	return runtimeContextTag + string(kind) + `">`
}

func PluginContext(plugin, body string) string {
	return frameContext(pluginContextTag+plugin+`">`, body)
}

func HookContext(body string) string {
	return hookContextTag + "\n" + QuoteContextTags(body) + "\n</hook-context>"
}

// IsAddedContext reports whether a part of a user message came from a plugin or
// a hook.
func IsAddedContext(text string) bool {
	return strings.HasPrefix(text, pluginContextTag) || strings.HasPrefix(text, hookContextTag)
}

// Only the composer may open or end a context block. Quote the same
// delimiters in user text and in the contents of a block.
func QuoteContextTags(text string) string {
	for _, tag := range []string{"<flame-context", "</flame-context", hookContextTag, "</hook-context>"} {
		text = strings.ReplaceAll(text, tag, "&lt;"+tag[1:])
	}
	return text
}

func frameContext(opening, body string) string {
	return opening + "\n" + QuoteContextTags(body) + "\n</flame-context>"
}

// Per-call text follows the conversation so providers cannot hoist it into
// the cached instruction prefix. Scope reserves metadata for replay state.
func (kind ContextKind) Message(body string) chat.Message {
	return chat.NewUserMessage(chat.NewTextPart(frameContext(kind.Opening(), body)))
}

func ContextOf(message chat.Message) (ContextKind, bool) {
	if message.Role != chat.RoleUser || len(message.Parts) != 1 {
		return "", false
	}
	value, found := strings.CutPrefix(message.Parts[0].Text, runtimeContextTag)
	if !found {
		return "", false
	}
	kind, _, found := strings.Cut(value, "\">")
	return ContextKind(kind), found
}
