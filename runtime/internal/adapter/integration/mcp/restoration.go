package mcp

import (
	"context"
	"errors"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/frame"
	framehost "github.com/Tangerg/frame/host"
	"github.com/Tangerg/frame/process/runner"
	framevalue "github.com/Tangerg/frame/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (s *Installed) restoreRetained(ctx context.Context, original framevalue.Digest, grant framehost.ScopeGrant) error {
	use, err := s.host.AcquireRecord(ctx, original.String(), framehost.UseConfig{Owner: s.owner, Scope: grant})
	if errors.Is(err, errBindingNotAccepted) {
		return nil
	}
	if err != nil {
		// Cleanup can report cancellation while the original wait and owner are live.
		interrupted := errors.Join(frame.ContextError(ctx), frame.ContextError(s.owner.Context()), s.host.Admission().RecoveryError())
		cause := plugins.FrameworkError(err)
		return &restorationFailure{
			binding: original,
			refused: interrupted == nil && restorationRefused(cause),
			cause:   errors.Join(cause, interrupted),
		}
	}
	_, err = use.Close(context.WithoutCancel(ctx))
	return err
}

type restorationFailure struct {
	binding framevalue.Digest
	refused bool
	cause   error
}

func (e *restorationFailure) Error() string {
	return "mcp: restore original binding: " + e.cause.Error()
}

func (e *restorationFailure) Unwrap() error { return e.cause }

func restorationRefused(cause error) bool {
	switch {
	case errors.Is(cause, framehost.ErrFenced), errors.Is(cause, framehost.ErrRecoveryRequired),
		errors.Is(cause, runner.ErrUnknown), errors.Is(cause, frame.ErrUnconfirmedRelease):
		return false
	default:
		return errors.Is(cause, pluginmcp.ErrBackendContractMismatch) || errors.Is(cause, sdk.ErrConnectionClosed) ||
			errors.Is(cause, plugin.ErrUnavailable) || errors.Is(cause, plugin.ErrStale)
	}
}

func (p *Pool) RestorationFailure(id mcpserver.ID, activation plugin.Activation) (definite bool, err error) {
	p.inner.mu.Lock()
	defer p.inner.mu.Unlock()
	current := p.inner.find(id)
	if current == nil || current.connectionState() != mcpserver.ConnectionFailed {
		return false, nil
	}
	failure, found := errors.AsType[*restorationFailure](current.cause)
	if !found || failure.binding != activation.Identity() {
		return false, nil
	}
	return failure.refused, current.cause
}
