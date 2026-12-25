package plugins

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/runtime/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// InstallationIntent is this Coordinator's part of one Frame installation
// transition. Frame hands it unchanged to the owner projection, which runs it
// in the transaction that commits the change.
type InstallationIntent struct {
	Management      plugin.Management
	FollowCatalog   string
	ExpectedVersion string
	release         plugin.Release
	settle          func(context.Context, framehost.InstallationChange, []framevalue.Digest) error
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

func (c *Coordinator) SetEnablement(ctx context.Context, target InstallationTarget, release framevalue.Digest, enabled bool, reply operation.Reply[Inspection]) error {
	before, err := c.target(ctx, target, release)
	if err != nil {
		return err
	}
	if before.Installation.Enabled() == enabled {
		return c.unchanged(ctx, before, reply)
	}
	next := before
	if enabled {
		next.Installation, err = before.Installation.Enable(before.Selected)
		if err != nil {
			return err
		}
	} else {
		next.Installation = before.Installation.Disable()
	}
	return c.commitReleaseChange(ctx, before, next, reply)
}

func (c *Coordinator) Uninstall(ctx context.Context, target InstallationTarget, reply operation.Reply[struct{}]) error {
	id := target.ID
	before, err := c.target(ctx, target, framevalue.Digest{})
	if err != nil {
		return err
	}
	if before.Installation.Enabled() {
		return plugin.ErrInUse
	}
	// A disabled installation cannot acquire new uses. A different activation
	// invalidates the captured version, but a restart does not prove old uses exited.
	retained, err := c.catalog.ProtectsInstallation(ctx, id)
	if err != nil {
		return err
	}
	if retained {
		return plugin.ErrInUse
	}
	changes := presenceChanges(before.Selected)
	var released []framevalue.Digest
	intent := InstallationIntent{ExpectedVersion: target.Version, settle: func(tx context.Context, change framehost.InstallationChange, removed []framevalue.Digest) error {
		if change.Before == nil || change.After != nil || change.Before.ID != id.Host() {
			return plugin.ErrStale
		}
		return reply(tx, func(tx context.Context) (struct{}, error) {
			if err := c.bindings.checkRemoval(tx, before); err != nil {
				return struct{}{}, err
			}
			release, err := c.catalog.Get(tx, change.Before.Release)
			if err != nil {
				return struct{}{}, err
			}
			changes.servers, err = release.InstallationServerIDs(id)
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
	if len(changes.servers) != 0 {
		changes.add(invalidation.Approvals)
	}
	c.realizeInstallationChange(ctx, id, changes, commitErr, released...)
	return nil
}
