package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (c *Coordinator) SetReleaseTracking(ctx context.Context, target InstallationTarget, expected framevalue.Digest, catalog string, reply operation.Reply[Inspection]) error {
	if catalog != "" && !c.sources.Trusted(catalog) {
		return plugin.ErrUntrusted
	}
	before, err := c.target(ctx, target, expected)
	if err != nil {
		return err
	}
	accept, err := c.prepareReceipt(ctx, before.Installation, before.Selected, reply)
	if err != nil {
		return err
	}
	err = c.transact(ctx, func(ctx context.Context) error {
		current, err := c.target(ctx, target, expected)
		if err != nil {
			return err
		}
		if catalog != "" && current.Management != plugin.Manual {
			return plugin.Refuse(errors.New("the plugin is updated together with Flame"))
		}
		if catalog != "" && !releasecatalog.Stable(current.Selected.Version()) {
			return plugin.Refuse(errors.New("only a plugin with a stable version can follow a catalog"))
		}
		if catalog != current.FollowCatalog {
			if err := c.store.SaveReleaseTracking(ctx, target.ID, target.Version, catalog); err != nil {
				return err
			}
		}
		return accept(ctx)
	})
	if err == nil && before.FollowCatalog != catalog {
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

func (c *Coordinator) RunReleaseTracking(ctx context.Context, interval time.Duration) {
	timer := time.NewTicker(interval)
	defer timer.Stop()
	for ctx.Err() == nil {
		c.checkFollowedReleases(ctx)
		select {
		case <-ctx.Done():
			return
		case <-c.followWake:
		case <-timer.C:
		}
	}
}

func (c *Coordinator) checkFollowedReleases(ctx context.Context) {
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
		if err := c.followRelease(ctx, before); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "plugin following could not stage a release",
				telemetry.InstallationID(before.Installation.ID()), telemetry.Error(err))
		}
	}
}

func (c *Coordinator) followRelease(ctx context.Context, before plugin.Snapshot) error {

	entries, err := c.sources.Entries(ctx, before.FollowCatalog)
	if err != nil {
		return err
	}
	id := before.Installation.ID()
	// Catalog releases are ordered newest first within each package.
	for _, entry := range entries {
		if entry.Name != before.Selected.Name() || !releasecatalog.Upgrade(before.Selected.Version(), entry.Version) {
			continue
		}
		var after Inspection
		err := c.Stage(ctx, InstallationTarget{ID: id, Version: before.Version}, PackageInput{Source: entry.Source}, operation.DirectReply(&after))
		if err != nil {
			return fmt.Errorf("stage catalog release %s %s: %w", entry.Name, entry.Version, err)
		}
		slog.InfoContext(ctx, "plugin update staged for review", telemetry.InstallationID(id), slog.String("version", after.Staged.Version()))
		break
	}
	return nil
}
