package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	framehost "github.com/Tangerg/frame/host"
	framevalue "github.com/Tangerg/frame/value"
)

type installationCommitKey struct{}
type installationReleaseKey struct{}
type installationPreparationKey struct{}

type installationCommit func(context.Context, framehost.InstallationChange, []framevalue.Digest) error

func withInstallationCommit(ctx context.Context, commit installationCommit) context.Context {
	return context.WithValue(ctx, installationCommitKey{}, commit)
}

// The owner projection supplies the transaction for this admitted change.
func SettleInstallationCommit(ctx context.Context, change framehost.InstallationChange, released []framevalue.Digest) error {
	if commit, found := ctx.Value(installationCommitKey{}).(installationCommit); found {
		return commit(ctx, change, released)
	}
	return nil
}

func PrepareInstallationProjection(ctx context.Context) error {
	if prepare, found := ctx.Value(installationPreparationKey{}).(func(context.Context) error); found {
		return prepare(ctx)
	}
	return nil
}

// The transaction must store the declaration from which Frame admitted this installation.
func PreparedInstallationRelease(ctx context.Context, digest framevalue.Digest) (plugin.Release, error) {
	release, found := ctx.Value(installationReleaseKey{}).(plugin.Release)
	if !found || release.Digest() != digest {
		return plugin.Release{}, fmt.Errorf("%w: installation release %s was not prepared", plugin.ErrStale, digest)
	}
	return release, nil
}

func installRelease(ctx context.Context, host framehost.Host, packages packages, installation plugin.Installation, release plugin.Release) error {
	projection, err := packages.Project(release)
	if err != nil {
		return err
	}
	if err := RegisterFrameworkRelease(host, projection); err != nil {
		return err
	}
	configuration, err := EncodeFrameworkConfiguration(installation.Snapshot())
	if err != nil {
		return err
	}
	_, err = host.Install(context.WithValue(ctx, installationReleaseKey{}, release), framehost.InstallationConfig{
		ID: installation.ID().Host(), Plugin: projection.Plugin, Configuration: configuration, Enabled: installation.Enabled(),
	})
	return err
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
	bound := withInstallationCommit(ctx, func(tx context.Context, change framehost.InstallationChange, _ []framevalue.Digest) error {
		if change.After == nil || change.After.ID != id.Host() || change.After.Enabled != enabled {
			return plugin.ErrStale
		}
		return reply(tx, func(context.Context) (bool, error) {
			return change.After.Enabled, nil
		})
	})
	reconcile, err := c.commitInstallationChange(bound, before, installation, before.Selected)
	if framehost.InstallationConclusion(err) != framehost.Committed {
		return err
	}

	c.reconcileCommittedInstallation(ctx, id, reconcile, err)
	return nil
}

func (c *Coordinator) Uninstall(ctx context.Context, id identity.InstallationID, reply operation.Reply[struct{}]) error {
	var servers []mcpserver.ID
	var released []framevalue.Digest
	bound := withInstallationCommit(ctx, func(tx context.Context, change framehost.InstallationChange, removed []framevalue.Digest) error {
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
	})
	commitErr := c.framework.Uninstall(bound, id.Host())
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
