package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/sdk/go/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// InstallationIntent is this Coordinator's part of one Frame installation
// transition. Frame hands it unchanged to the owner projection, which runs it
// in the transaction that commits the change.
type InstallationIntent struct {
	release plugin.Release
	prepare func(context.Context) error
	settle  func(context.Context, framehost.InstallationChange, []framevalue.Digest) error
}

// Prepare runs before the projection is written.
func (i InstallationIntent) Prepare(ctx context.Context) error {
	if i.prepare == nil {
		return nil
	}
	return i.prepare(ctx)
}

// Release is the declaration from which Frame admitted a new installation; the
// transaction must store it.
func (i InstallationIntent) Release(digest framevalue.Digest) (plugin.Release, error) {
	if i.release.Digest() != digest {
		return plugin.Release{}, fmt.Errorf("%w: installation release %s was not prepared", plugin.ErrStale, digest)
	}
	return i.release, nil
}

// Settle checks the committed change and acknowledges its command.
func (i InstallationIntent) Settle(ctx context.Context, change framehost.InstallationChange, released []framevalue.Digest) error {
	if i.settle == nil {
		return nil
	}
	return i.settle(ctx, change, released)
}

func (c *Coordinator) SetEnablement(ctx context.Context, id identity.InstallationID, enabled bool, reply operation.Reply[bool]) error {
	before, err := c.installationSnapshot(ctx, id)
	if err != nil {
		return err
	}
	if before.Installation.Enabled() == enabled {
		return reply(ctx, func(tx context.Context) (bool, error) {
			current, err := c.installationSnapshot(tx, id)
			if err != nil {
				return false, err
			}
			if current.Installation.Enabled() != enabled {
				return false, plugin.ErrStale
			}
			return enabled, nil
		})
	}

	installation := before.Installation
	if enabled {
		installation, err = installation.Enable(before.Selected)
		if err != nil {
			return err
		}
	} else {
		installation = installation.Disable()
	}
	intent := InstallationIntent{settle: func(tx context.Context, change framehost.InstallationChange, _ []framevalue.Digest) error {
		if change.After == nil || change.After.ID != id.Host() || change.After.Enabled != enabled {
			return plugin.ErrStale
		}
		return reply(tx, func(context.Context) (bool, error) {
			return change.After.Enabled, nil
		})
	}}
	reconcile, err := c.commitInstallationChange(ctx, before, installation, before.Selected, intent)
	if framehost.InstallationConclusion(err) != framehost.Committed {
		return err
	}

	c.reconcileCommittedInstallation(ctx, id, reconcile, err)
	return nil
}

func (c *Coordinator) Uninstall(ctx context.Context, id identity.InstallationID, reply operation.Reply[struct{}]) error {
	var servers []mcpserver.ID
	var released []framevalue.Digest
	intent := InstallationIntent{settle: func(tx context.Context, change framehost.InstallationChange, removed []framevalue.Digest) error {
		if change.Before == nil || change.After != nil || change.Before.ID != id.Host() {
			return plugin.ErrStale
		}
		return reply(tx, func(tx context.Context) (struct{}, error) {
			release, err := c.catalog.Get(tx, change.Before.Release)
			if err != nil {
				return struct{}{}, err
			}
			servers, err = release.InstallationServerIDs(id)
			released = removed
			return struct{}{}, err
		})
	}}
	commitErr := c.framework.host.Uninstall(ctx, id.Host(), intent)
	if framehost.InstallationConclusion(commitErr) != framehost.Committed {
		if errors.Is(commitErr, framehost.ErrUnavailable) {
			return errors.Join(plugin.ErrNotFound, commitErr)
		}
		return FrameworkError(commitErr)
	}

	ownerCtx, finish := c.realizationContext(ctx)
	defer finish()
	withdrawErr := c.connections.WithdrawInstallation(ownerCtx, servers)
	c.publish.Notify(invalidation.Notice{Resource: invalidation.Plugins}, invalidation.Notice{Resource: invalidation.Skills})
	reconcileErr := c.connections.ReconcileInstallation(ownerCtx, servers)
	if err := errors.Join(commitErr, withdrawErr, reconcileErr, c.packages.Reclaim(ownerCtx, released...)); err != nil {
		slog.WarnContext(ownerCtx, "committed plugin removal could not fully reconcile", telemetry.InstallationID(id), telemetry.Error(err))
	}
	return nil
}
