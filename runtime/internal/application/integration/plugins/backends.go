package plugins

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// BackendState says how the process of an enabled plugin stands.
type BackendState string

const (
	// BackendIdle starts with its next use.
	BackendIdle     BackendState = "idle"
	BackendStarting BackendState = "starting"
	BackendRunning  BackendState = "running"
	// BackendFailed could not start or ended on its own. Its next use tries again.
	BackendFailed BackendState = "failed"
)

type BackendStatus struct {
	InstallationID identity.InstallationID
	State          BackendState
}

// backends are the processes of the installed plugins. Follow brings them into
// line with a committed change of the plugins or of the choices between them.
type backends interface {
	Follow(context.Context) error
	Statuses(context.Context) ([]BackendStatus, error)
	Restart(context.Context, identity.InstallationID) error
}

// Backends lists the enabled plugins that have one.
func (c *Coordinator) Backends(ctx context.Context) ([]BackendStatus, error) {
	return c.backends.Statuses(ctx)
}

// RestartBackend replaces the process of a plugin, whatever its state is.
func (c *Coordinator) RestartBackend(ctx context.Context, id identity.InstallationID, reply operation.Reply[BackendStatus]) error {
	snapshot, err := c.installationSnapshot(ctx, id)
	if err != nil {
		return err
	}
	title := snapshot.Selected.Label().Title
	if _, serves := snapshot.Selected.Backend(); !serves {
		return fmt.Errorf("%w: %s has no backend", plugin.ErrInvalid, title)
	}
	if !snapshot.Installation.Enabled() {
		return plugin.Disabled.Require(title)
	}
	if err := reply(ctx, func(context.Context) (BackendStatus, error) {
		return BackendStatus{InstallationID: id, State: BackendStarting}, nil
	}); err != nil {
		return err
	}
	ctx, finish := c.realizationContext(ctx)
	defer finish()
	if err := c.backends.Restart(ctx, id); err != nil {
		slog.ErrorContext(ctx, "an accepted restart of a backend could not begin", telemetry.InstallationID(id), telemetry.Error(err))
	}
	return nil
}
