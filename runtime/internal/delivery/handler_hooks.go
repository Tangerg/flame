package delivery

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (h *handler) ListHooks(ctx context.Context, in protocol.WorkspaceRequest) (*protocol.Hooks, error) {
	location, err := h.WorkspaceDiscovery.Require(ctx, in.WorkspaceID)
	if err != nil {
		return nil, wireWorkspaceTargetError(err, protocol.ErrWorkspaceUnavailable)
	}
	inspection, err := h.Hooks.Inspect(ctx, location)
	if err != nil {
		return nil, wireHookError(err, protocol.ErrWorkspaceUnavailable)
	}
	return presentHooks(inspection)
}

func presentHooks(inspection hooks.Inspection) (*protocol.Hooks, error) {
	out := &protocol.Hooks{Version: inspection.Version(), Trusted: inspection.Trusted(), Items: make([]protocol.Hook, 0, len(inspection.Hooks))}
	if root := inspection.RepositoryRoot; root != "" {
		out.Root = &protocol.Root{ID: inspection.RepositoryID, Label: filepath.Base(root), HostPath: root}
	}
	for i, h := range inspection.Hooks {
		event, ok := presentHookEvent(h.Event)
		if !ok {
			return nil, fmt.Errorf("delivery: unsupported hook event %q", h.Event)
		}
		scope, ok := presentHookScope(h.Scope)
		if !ok {
			return nil, fmt.Errorf("delivery: unsupported hook scope %q", h.Scope)
		}
		id := protocol.ContentDigest(fmt.Appendf(nil, "%s/%q/%d", inspection.WorkspaceID, h.Source, i))
		out.Items = append(out.Items, protocol.Hook{
			ID: id, Event: event, Scope: scope, Source: h.Source, Matcher: h.Matcher, Command: h.Command, Inject: h.Inject,
			TimeoutMS: h.EffectiveTimeoutMillis(), FailurePolicy: h.FailurePolicy.Effective(), Active: h.Scope == hook.ScopeGlobal || out.Trusted,
		})
	}
	return out, nil
}

func presentHookEvent(event hook.Event) (protocol.HookEvent, bool) {
	switch event {
	case hook.PreToolUse:
		return protocol.HookEventPreToolUse, true
	case hook.PostToolUse:
		return protocol.HookEventPostToolUse, true
	case hook.UserPromptSubmit:
		return protocol.HookEventUserPromptSubmit, true
	case hook.SessionStart:
		return protocol.HookEventSessionStart, true
	case hook.PreCompact:
		return protocol.HookEventPreCompact, true
	case hook.Stop:
		return protocol.HookEventStop, true
	case hook.Notification:
		return protocol.HookEventNotification, true
	default:
		return "", false
	}
}

func presentHookScope(scope hook.Scope) (protocol.HookScope, bool) {
	switch scope {
	case hook.ScopeGlobal:
		return protocol.HookScopeGlobal, true
	case hook.ScopeRepository:
		return protocol.HookScopeRepository, true
	default:
		return "", false
	}
}

func (h *handler) commitHookTrust(ctx context.Context, in protocol.SetHookTrustRequest, outcome atomicOutcome) error {
	location, err := h.WorkspaceDiscovery.Require(ctx, in.WorkspaceID)
	if err != nil {
		return wireWorkspaceTargetError(err, protocol.ErrWorkspaceChanged)
	}
	complete := atomicReply(outcome.complete, func(value hooks.Inspection) ([]byte, error) {
		result, err := presentHooks(value)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, result)
	})
	err = h.Hooks.SetRepositoryTrust(ctx, location, in.Version, in.Trusted, complete)
	return wireHookError(err, protocol.ErrWorkspaceChanged)
}

func wireHookError(err, unavailable error) error {
	if invalid, known := hookConfigurationFailure(err); known {
		return invalid
	}
	switch {
	case errors.Is(err, hooks.ErrChanged):
		return protocol.ErrWorkspaceChanged
	case errors.Is(err, hooks.ErrNoAuthority):
		return protocol.ErrLaunchForbidden
	default:
		return wireWorkspaceTargetError(err, unavailable)
	}
}

func hookConfigurationFailure(err error) (protocol.Failure, bool) {
	invalid, ok := errors.AsType[*hooks.ConfigurationError](err)
	if !ok {
		return nil, false
	}
	return protocol.NewFailure(protocol.ErrHooksInvalid, invalid.Reason, err), true
}
