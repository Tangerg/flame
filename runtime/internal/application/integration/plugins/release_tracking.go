package plugins

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/releasecatalog"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/frame/sdk/go/value"
)

type ReleaseSource interface {
	Read(context.Context, string) (releasecatalog.Index, error)
	Fetch(context.Context, releasecatalog.Entry) (Candidate, error)
}

func (c *Coordinator) SetReleaseTracking(ctx context.Context, id identity.InstallationID, expected value.Digest, catalog string, reply operation.Reply[string]) error {
	err := c.transact(ctx, func(tx context.Context) error {
		current, err := c.installationSnapshot(tx, id)
		if err != nil {
			return err
		}
		if current.Selected.Digest() != expected {
			return plugin.ErrStale
		}
		if catalog != "" && !releasecatalog.Stable(current.Selected.Version()) {
			return fmt.Errorf("%w: following requires a selected stable semantic version", plugin.ErrInvalid)
		}
		return reply(tx, func(tx context.Context) (string, error) {
			return catalog, c.store.SaveReleaseTracking(tx, id, catalog)
		})
	})
	if err == nil {
		c.publish.Notify(invalidation.Notice{Resource: invalidation.Plugins})
		if catalog != "" {
			select {
			case c.followWake <- struct{}{}:
			default:
			}
		}
	}
	return err
}

func (c *Coordinator) RunReleaseTracking(ctx context.Context, source ReleaseSource, interval time.Duration) {
	timer := time.NewTicker(interval)
	defer timer.Stop()
	for ctx.Err() == nil {
		c.checkFollowedReleases(ctx, source)
		select {
		case <-ctx.Done():
			return
		case <-c.followWake:
		case <-timer.C:
		}
	}
}

func (c *Coordinator) checkFollowedReleases(ctx context.Context, source ReleaseSource) {
	installations, err := c.store.List(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "could not read plugin release tracking", telemetry.Error(err))
		}
		return
	}
	for _, before := range installations {
		if ctx.Err() != nil {
			return
		}
		if before.FollowCatalog == "" || before.Staged != nil {
			continue
		}
		if err := c.followRelease(ctx, source, before); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "plugin following could not select a release",
				telemetry.InstallationID(before.Installation.ID()), telemetry.Error(err))
		}
	}
}

func (c *Coordinator) followRelease(ctx context.Context, source ReleaseSource, before plugin.Snapshot) (err error) {
	index, err := source.Read(ctx, before.FollowCatalog)
	if err != nil {
		return err
	}
	entry, found := index.Newer(before.Selected.Name(), before.Selected.Version(), runtime.GOOS, runtime.GOARCH)
	if !found {
		return nil
	}
	candidate, err := source.Fetch(ctx, entry)
	if err != nil {
		return err
	}
	id := before.Installation.ID()
	defer finishCandidate(ctx, candidate, id, &err)
	staged, err := before.Installation.Stage(before.Selected, candidate.Release())
	if err != nil {
		return err
	}
	// Stage and select share the Frame projection transaction. A pending
	// manual candidate or a changed tracking decision wins before staging.
	bound := context.WithValue(ctx, installationPreparationKey{}, func(tx context.Context) error {
		current, err := c.installationSnapshot(tx, id)
		if err != nil {
			return err
		}
		if current.FollowCatalog != before.FollowCatalog || current.Selected.Digest() != before.Selected.Digest() ||
			current.Staged != nil {
			return plugin.ErrStale
		}
		return c.store.Stage(tx, staged)
	})
	if err := c.selectRelease(bound, before, staged, nil); err != nil {
		return fmt.Errorf("follow plugin %s %s: %w", entry.Package, entry.Version, err)
	}
	slog.InfoContext(ctx, "plugin followed a newer release", telemetry.InstallationID(id), slog.String("version", entry.Version))
	return nil
}
