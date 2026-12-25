package delivery

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	hookdata "github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListHooks(ctx context.Context, in protocol.WorkspaceRequest) (*protocol.Hooks, error) {

	location, err := s.workspaceDiscovery.Require(ctx, in.WorkspaceID)
	if err != nil {
		return nil, workspaceTargetError(err, protocol.ErrWorkspaceUnavailable)
	}
	inspection, err := s.hooks.Inspect(ctx, location.Path())
	if err != nil {
		return nil, hookError(err, protocol.ErrWorkspaceUnavailable)
	}
	if inspection.WorkspaceID != in.WorkspaceID {
		return nil, protocol.ErrWorkspaceUnavailable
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
			return nil, fmt.Errorf("hooks.list: unsupported hook event %q", h.Event)
		}
		scope, ok := presentHookScope(h.Scope)
		if !ok {
			return nil, fmt.Errorf("hooks.list: unsupported hook scope %q", h.Scope)
		}
		id := protocol.ContentDigest(fmt.Appendf(nil, "%s/%q/%d", inspection.WorkspaceID, h.Source, i))
		out.Items = append(out.Items, protocol.Hook{
			ID: id, Event: event, Scope: scope, Source: h.Source, Matcher: h.Matcher, Command: h.Command, Inject: h.Inject,
			TimeoutMS: h.EffectiveTimeoutMillis(), FailurePolicy: h.FailurePolicy.Effective(), Active: h.Scope == hookdata.ScopeGlobal || out.Trusted,
		})
	}
	return out, nil
}

func presentHookEvent(event hookdata.Event) (protocol.HookEvent, bool) {
	switch event {
	case hookdata.PreToolUse:
		return protocol.HookEventPreToolUse, true
	case hookdata.PostToolUse:
		return protocol.HookEventPostToolUse, true
	case hookdata.UserPromptSubmit:
		return protocol.HookEventUserPromptSubmit, true
	case hookdata.SessionStart:
		return protocol.HookEventSessionStart, true
	case hookdata.PreCompact:
		return protocol.HookEventPreCompact, true
	case hookdata.Stop:
		return protocol.HookEventStop, true
	case hookdata.Notification:
		return protocol.HookEventNotification, true
	default:
		return "", false
	}
}

func presentHookScope(scope hookdata.Scope) (protocol.HookScope, bool) {
	switch scope {
	case hookdata.ScopeGlobal:
		return protocol.HookScopeGlobal, true
	case hookdata.ScopeRepository:
		return protocol.HookScopeRepository, true
	default:
		return "", false
	}
}

func (s *Handler) commitHookTrust(ctx context.Context, in protocol.SetHookTrustRequest, outcome atomicOutcome) error {

	location, err := s.workspaceDiscovery.Require(ctx, in.WorkspaceID)
	if err != nil {
		return workspaceTargetError(err, protocol.ErrWorkspaceChanged)
	}
	complete := atomicReply(outcome.complete, func(value hooks.Inspection) ([]byte, error) {
		result, err := presentHooks(value)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, result)
	})
	err = s.hooks.SetRepositoryTrust(ctx, location.Path(), in.WorkspaceID, in.Version, in.Trusted, complete)
	return hookError(err, protocol.ErrWorkspaceChanged)
}

func hookError(err, unavailable error) error {
	if invalid := hookConfigurationProblem(err); invalid != nil {
		return invalid
	}
	switch {
	case errors.Is(err, hooks.ErrChanged):
		return protocol.ErrWorkspaceChanged
	case errors.Is(err, hooks.ErrNoAuthority):
		return protocol.ErrLaunchForbidden
	default:
		return workspaceTargetError(err, unavailable)
	}
}

func hookConfigurationProblem(err error) error {
	invalid, ok := errors.AsType[*hooks.ConfigurationError](err)
	if !ok {
		return nil
	}
	return protocol.NewFailure(protocol.ErrHooksInvalid, invalid.Reason, err)
}
