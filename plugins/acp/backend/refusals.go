package main

import (
	"cmp"
	"errors"
	"strings"

	"github.com/Tangerg/acp"
	frame "github.com/Tangerg/frame/sdk/go"
)

// The session view explains each code in the reader's words.
const (
	notAllowed           = "not_allowed"
	workspaceUnavailable = "workspace_unavailable"
	agentUnavailable     = "agent_unavailable"
	agentChanged         = "agent_changed"
	agentFailed          = "agent_failed"
	signInRequired       = "sign_in_required"
	sessionUnavailable   = "session_unavailable"
	sessionDisconnected  = "session_disconnected"
	invalidPrompt        = "invalid_prompt"
	turnConflict         = "turn_conflict"
	permissionClosed     = "permission_closed"
)

func refuse(code, message string) error { return &frame.Refusal{Code: code, Message: message} }

// refusal is what the agent answered instead of a result. Without an answer the
// effect of a request is unknown, and refusal returns nil.
func (l *agentLink) refusal(err error) error {
	if errors.Is(err, acp.ErrAuthRequired) {
		return refuse(signInRequired, l.signIn)
	}
	if answer, found := errors.AsType[*acp.Error](err); found {
		return refuse(agentFailed, agentWords(answer))
	}
	return nil
}

// unavailable refuses a request that leaves nothing behind when it fails.
func (l *agentLink) unavailable(err error) error {
	return cmp.Or(l.refusal(err), refuse(agentUnavailable, "the agent did not answer: "+err.Error()))
}

func agentWords(answer *acp.Error) string {
	return bounded(strings.TrimPrefix(answer.Error(), "acp: "), maximumTitleBytes)
}

// signInAdvice is how the agent wants to be signed in to.
func signInAdvice(methods []acp.AuthMethod) string {
	for _, method := range methods {
		var advice acp.Opt[string]
		switch method := method.(type) {
		case *acp.AuthMethodAgent:
			advice = method.Description
		case *acp.AuthMethodTerminal:
			advice = method.Description
		}
		if text, given := advice.Get(); given && text != "" {
			return text
		}
	}
	return "authenticate the ACP agent on the execution machine"
}
