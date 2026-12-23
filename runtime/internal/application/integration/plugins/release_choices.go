package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/runtime/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (c *Coordinator) Stage(ctx context.Context, target InstallationTarget, input PackageInput, reply operation.Reply[Inspection]) (err error) {
	id := target.ID
	snapshot, err := c.target(ctx, target, framevalue.Digest{})
	if err != nil {
		return err
	}
	candidate, err := c.sources.Acquire(ctx, input)
	if err != nil {
		return fmt.Errorf("%w: %w", plugin.ErrPackage, err)
	}
	defer finishCandidate(ctx, candidate, id, &err)
	release := candidate.Release()
	staged, err := snapshot.Installation.Stage(snapshot.Selected, release, input.Source)
	if err != nil {
		return err
	}
	previous := snapshot.Staged
	if previous != nil && previous.Digest() != release.Digest() {
		used, err := c.catalog.InUse(ctx, plugin.Dependency{InstallationID: id, Digest: previous.Digest()})
		if err != nil {
			return err
		}
		if used {
			return plugin.ErrInUse
		}
	}
	accept, err := c.prepareReceipt(ctx, snapshot.Installation, snapshot.Selected, reply)
	if err != nil {
		return err
	}
	// The download owns no slot. The write compares the version that authorized
	// it, including the tracking choice and any other candidate.
	err = c.transact(ctx, func(tx context.Context) error {
		if err := c.store.Stage(tx, target.Version, staged); err != nil {
			return err
		}
		return accept(tx)
	})
	if err != nil {
		return err
	}
	c.publish.Notify(invalidation.Notice{Resource: invalidation.Plugins})
	if previous == nil || previous.Digest() == release.Digest() {
		return nil
	}
	ownerCtx, finish := c.realizationContext(ctx)
	defer finish()
	if err := c.packages.Reclaim(ownerCtx, previous.Digest()); err != nil {
		slog.WarnContext(ownerCtx, "committed plugin staging could not reclaim the previous release", telemetry.InstallationID(id), telemetry.Error(err))
	}
	return nil
}

func (c *Coordinator) Select(ctx context.Context, target InstallationTarget, digest framevalue.Digest, reply operation.Reply[Inspection]) error {
	before, err := c.target(ctx, target, framevalue.Digest{})
	if err != nil {
		return err
	}
	if before.Staged == nil || before.Staged.Digest() != digest {
		return plugin.ErrUnavailable
	}
	installation, err := before.Installation.Select(before.Selected, *before.Staged)
	if err != nil {
		return err
	}
	return c.commitReleaseChange(ctx, before, installation, *before.Staged, reply)
}

func (c *Coordinator) commitReleaseChange(ctx context.Context, before plugin.Snapshot, installation plugin.Installation, selected plugin.Release, reply operation.Reply[Inspection]) error {
	id, digest := installation.ID(), selected.Digest()
	if installation.Enabled() {
		if err := c.packages.Prepare(ctx, installation, selected); err != nil {
			return fmt.Errorf("%w: prepare selected release: %w", plugin.ErrUnavailable, err)
		}
	}
	accept, err := c.prepareReceipt(ctx, installation, selected, reply)
	if err != nil {
		return err
	}
	reconcile, err := changedServerIDs(installation, before, selected)
	if err != nil {
		return err
	}
	var changes catalogChanges
	var released []framevalue.Digest
	intent := InstallationIntent{Management: plugin.Manual, settle: func(tx context.Context, change framehost.InstallationChange, removed []framevalue.Digest) error {
		if change.After == nil || change.After.ID != id.Host() || change.After.Release != digest || change.After.Enabled != installation.Enabled() {
			return plugin.ErrStale
		}
		if installation.Enabled() {
			if err := c.bindings.checkActivation(tx, id); err != nil {
				return err
			}
		}
		next := plugin.Snapshot{Installation: installation, Selected: selected}
		affected, err := c.bindings.installationChanges(tx, before, next, reconcile)
		if err != nil {
			return err
		}
		changes, released = affected, removed
		return accept(tx)
	}}
	err = c.framework.update(ctx, before, installation, selected, intent)
	if framehost.InstallationConclusion(err) != framehost.Committed {
		return err
	}
	c.reconcileCommittedInstallation(ctx, id, reconcile, changes, err, released...)
	return nil
}

func finishCandidate(ctx context.Context, candidate Candidate, id identity.InstallationID, outcome *error) {
	if *outcome != nil {
		*outcome = errors.Join(*outcome, candidate.Discard(ctx))
		return
	}
	if err := candidate.Close(); err != nil {
		slog.WarnContext(ctx, "committed plugin command could not release its candidate", telemetry.InstallationID(id), telemetry.Error(err))
	}
}
