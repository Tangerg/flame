package protocol

import "github.com/Tangerg/flame/sdk/go/hook"

//flame:enum
type HookEvent string

const (
	HookEventPreToolUse       = HookEvent(hook.PreToolUse)
	HookEventPostToolUse      = HookEvent(hook.PostToolUse)
	HookEventUserPromptSubmit = HookEvent(hook.UserPromptSubmit)
	HookEventSessionStart     = HookEvent(hook.SessionStart)
	HookEventPreCompact       = HookEvent(hook.PreCompact)
	HookEventStop             = HookEvent(hook.Stop)
	HookEventNotification     = HookEvent(hook.Notification)
)

type Hook struct {
	ID            string             `json:"id"`
	Event         HookEvent          `json:"event"`
	Matcher       string             `json:"matcher,omitempty"`
	Command       string             `json:"command,omitempty"`
	Inject        string             `json:"inject,omitempty"`
	TimeoutMS     int                `json:"timeoutMs"`
	FailurePolicy hook.FailurePolicy `json:"failurePolicy"`
	Scope         HookScope          `json:"scope"`
	Source        string             `json:"source"`
	Active        bool               `json:"active"`
}

//flame:enum
type HookScope string

const (
	HookScopeGlobal     = HookScope(hook.ScopeGlobal)
	HookScopeRepository = HookScope(hook.ScopeRepository)
)

type Hooks struct {
	Version string `json:"version"`
	Root    *Root  `json:"root,omitzero"`
	Trusted bool   `json:"trusted"`
	Items   []Hook `json:"items"`
}
type SetHookTrustRequest struct {
	WorkspaceID string `json:"workspaceId"`
	Version     string `json:"version"`
	Trusted     bool   `json:"trusted"`
}
