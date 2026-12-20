package dispatch

import (
	hookdata "github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerHookConditions(s *Shapes) {
	hookRules := []ConditionalRule{{
		RequiredAny: []string{"command", "inject"},
	}, {
		When:      whenPresent("command"),
		Forbidden: []string{"inject"},
	}, {
		When:      whenPresent("inject"),
		Forbidden: []string{"command", "matcher"},
	}}
	requiredHookEvents := make([]string, 0)
	for _, event := range hookdata.RequiredFailureEvents() {
		requiredHookEvents = append(requiredHookEvents, string(event))
	}
	hookRules = append(hookRules, ConditionalRule{
		When:          whenEquals("failurePolicy", string(hookdata.FailureRequired)),
		AllowedValues: []AllowedValueSet{{Field: "event", Values: requiredHookEvents}},
	})
	for _, event := range []protocol.HookEvent{protocol.HookEventUserPromptSubmit, protocol.HookEventSessionStart, protocol.HookEventPreCompact, protocol.HookEventStop, protocol.HookEventNotification} {
		hookRules = append(hookRules, ConditionalRule{
			When:      whenEquals("event", string(event)),
			Forbidden: []string{"matcher"},
		})
	}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Hook](), Rules: hookRules})
}

func registerHookValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.Hook](),
		Constraints: []FieldConstraint{
			{Field: "id", Kind: ConstraintNonEmpty}, {Field: "source", Kind: ConstraintNonEmpty},
			{Field: "timeoutMs", Kind: ConstraintNonNegative},
			{Field: "timeoutMs", Kind: ConstraintMaximum, Limit: hookdata.MaxTimeoutMillis},
		},
	})
	nonEmpty[protocol.SetHookTrustRequest](s, "workspaceId", "version")
	nonEmpty[protocol.Hooks](s, "version")
}
