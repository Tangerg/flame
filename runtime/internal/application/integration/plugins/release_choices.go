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

	framehost "github.com/Tangerg/frame/sdk/go/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (c *Coordinator) Stage(ctx context.Context, id identity.InstallationID, source string, reply operation.Reply[plugin.StagedRelease]) error {
	candidate, err := c.packages.Materialize(ctx, source)
	if err != nil {
		return fmt.Errorf("plugins: materialize package: %w", err)
	}
	return c.stageCandidate(ctx, id, candidate, nil, reply)
}

func (c *Coordinator) stageCandidate(ctx context.Context, id identity.InstallationID, candidate Candidate, tracking *plugin.Snapshot, reply operation.Reply[plugin.StagedRelease]) (err error) {
	defer finishCandidate(ctx, candidate, id, &err)
	release := candidate.Release()
	var previous *plugin.Release
	err = c.transact(ctx, func(tx context.Context) error {
		snapshot, err := c.installationSnapshot(tx, id)
		if err != nil {
			return err
		}
		// A download has no claim on the slot. Recheck the authority that
		// started it and leave a concurrently staged candidate untouched.
		if tracking != nil && (snapshot.FollowCatalog != tracking.FollowCatalog ||
			snapshot.Selected.Digest() != tracking.Selected.Digest() || snapshot.Staged != nil) {
			return plugin.ErrStale
		}
		staged, err := snapshot.Installation.Stage(snapshot.Selected, release)
		if err != nil {
			return err
		}
		return reply(tx, func(tx context.Context) (plugin.StagedRelease, error) {
			previous = snapshot.Staged
			return staged, c.store.Stage(tx, staged)
		})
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

func (c *Coordinator) Select(ctx context.Context, id identity.InstallationID, digest framevalue.Digest, reply operation.Reply[framevalue.Digest]) error {
	before, err := c.installationSnapshot(ctx, id)
	if err != nil {
		return err
	}
	if before.Staged == nil || before.Staged.Digest() != digest {
		return fmt.Errorf("%w: release %s is not staged", plugin.ErrStale, digest)
	}
	staged, err := before.Installation.Stage(before.Selected, *before.Staged)
	if err != nil {
		return err
	}
	installation, err := before.Installation.Select(before.Selected, staged)
	if err != nil {
		return err
	}
	return c.commitReleaseChange(ctx, before, installation, staged.Release(), func(tx context.Context) error {
		return reply(tx, func(tx context.Context) (framevalue.Digest, error) {
			return digest, c.store.SaveReleaseTracking(tx, id, "")
		})
	})
}

func (c *Coordinator) commitReleaseChange(ctx context.Context, before plugin.Snapshot, installation plugin.Installation, selected plugin.Release, settle func(context.Context) error) error {
	id, digest := installation.ID(), selected.Digest()
	var released []framevalue.Digest
	intent := InstallationIntent{settle: func(tx context.Context, change framehost.InstallationChange, removed []framevalue.Digest) error {
		if change.After == nil || change.After.ID != id.Host() || change.After.Release != digest {
			return plugin.ErrStale
		}
		released = removed
		return settle(tx)
	}}
	reconcile, err := c.commitInstallationChange(ctx, before, installation, selected, intent)
	if framehost.InstallationConclusion(err) != framehost.Committed {
		return err
	}
	c.reconcileCommittedInstallation(ctx, id, reconcile, err, released...)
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
