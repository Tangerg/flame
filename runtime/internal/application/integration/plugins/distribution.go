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
	framehost "github.com/Tangerg/frame/runtime/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Only existing installations enrolled in the distribution advance. A preset
// is a first-run decision, so absence never creates an installation on restart.
func (d Distribution) reconcile(ctx context.Context, framework *FrameworkDefinitions, store Store, packages packages, selections SelectionStore, compositions CompositionStore) (err error) {
	snapshots, err := store.List(ctx)
	if err != nil {
		return err
	}
	var changes []distributionChange
	defer func() {
		for _, change := range changes {
			err = errors.Join(err, change.candidate.Close())
		}
	}()
	for _, before := range snapshots {
		if before.Management != plugin.Distribution || before.Staged != nil {
			continue
		}
		item, ok := d.Find(before.Installation.DistributionEntry())
		if !ok || item.Entry.Source.SHA256 == before.Selected.Digest() {
			continue
		}
		next, err := item.prepare(ctx, packages, before)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !errors.Is(err, plugin.ErrDistributionReview) && !errors.Is(err, plugin.ErrGrantRequired) && !errors.Is(err, plugin.ErrInvalid) && !errors.Is(err, plugin.ErrUnavailable) && !errors.Is(err, plugin.ErrUntrusted) {
				return err
			}
			slog.WarnContext(ctx, "distribution update requires review", telemetry.InstallationID(before.Installation.ID()), telemetry.Error(err))
			continue
		}
		changes = append(changes, next)
	}
	if len(changes) == 0 {
		return nil
	}
	// The host is still starting. No consumers may observe the intermediate
	// graph. Each installation commits independently and is its own restart point.
	graph, err := readRequirementCatalog(ctx, store, selections, compositions)
	if err != nil {
		return err
	}
	for _, change := range changes {
		id := change.next.ID()
		current := graph.installations[id]
		if current.Version != change.before.Version {
			return plugin.ErrVersionConflict
		}
		after := change.candidate.Release()
		graph.installations[id] = plugin.Snapshot{Installation: change.next, Selected: after, Management: plugin.Distribution}
		if err := graph.checkActivation(id); err != nil {
			graph.installations[id] = current
			if errors.Is(err, ErrDependencyMissing) || errors.Is(err, plugin.ErrInvalid) {
				slog.WarnContext(ctx, "distribution update has unsatisfied dependencies", telemetry.InstallationID(id), telemetry.Error(err))
				continue
			}
			return err
		}
		// Frame checks outstanding Uses and durable business references under
		// the same admission as explicit selection. Idle processes retain bytes
		// until exit but do not decide which release new work may select.
		err := framework.update(ctx, current, change.next, after, InstallationIntent{Management: plugin.Distribution})
		if framehost.InstallationConclusion(err) != framehost.Committed {
			if errors.Is(err, plugin.ErrInUse) {
				slog.InfoContext(ctx, "distribution update deferred for retained work", telemetry.InstallationID(id))
				graph.installations[id] = current
				continue
			}
			return fmt.Errorf("plugins: update distribution package %q: %w", after.Name(), err)
		}
		if err != nil {
			return fmt.Errorf("plugins: reconcile committed distribution package %q: %w", after.Name(), err)
		}
	}
	return nil
}

type distributionChange struct {
	before    plugin.Snapshot
	next      plugin.Installation
	candidate Candidate
}

func (item DistributionPackage) prepare(ctx context.Context, packages packages, before plugin.Snapshot) (_ distributionChange, err error) {
	candidate, err := item.Acquire(ctx, packages)
	if err != nil {
		return distributionChange{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, candidate.Discard(ctx))
		}
	}()
	release := candidate.Release()
	next, err := before.Upgrade(item.Entry.Source, release)
	if err != nil {
		return distributionChange{}, err
	}
	if err := packages.Prepare(ctx, next, release); err != nil {
		return distributionChange{}, err
	}
	realization, err := packages.Realize(ctx, next, release)
	if err != nil {
		return distributionChange{}, err
	}
	if realization.Release != ReleaseAvailable || len(realization.UnavailableBackends) != 0 {
		return distributionChange{}, plugin.ErrUnavailable
	}
	return distributionChange{before: before, next: next, candidate: candidate}, nil
}

// A management command only changes how the next startup treats this
// installation. It cannot select a release or consume a staged candidate.
func (c *Coordinator) SetManagement(ctx context.Context, target InstallationTarget, release framevalue.Digest, mode plugin.Management, reply operation.Reply[Inspection]) error {
	before, err := c.target(ctx, target, release)
	if err != nil {
		return err
	}
	if err := before.CheckManagement(mode); err != nil {
		return err
	}
	if before.Management == mode {
		return c.unchanged(ctx, before, reply)
	}
	if mode == plugin.Distribution {
		if _, found := c.sources.DistributionTarget(before.Installation.DistributionEntry()); !found || before.Staged != nil {
			return plugin.ErrUntrusted
		}
	}
	accept, err := c.prepareReceipt(ctx, before.Installation, before.Selected, reply)
	if err != nil {
		return err
	}
	err = c.transact(ctx, func(tx context.Context) error {
		if err := c.store.SaveManagement(tx, target.ID, target.Version, mode); err != nil {
			return err
		}
		return accept(tx)
	})
	if err == nil {
		c.publish.Notify(invalidation.Notice{Resource: invalidation.Plugins})
	}
	return err
}
