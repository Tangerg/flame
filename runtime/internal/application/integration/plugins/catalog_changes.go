package plugins

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
)

// Capture the affected catalogs inside the write, publish only after commit.
type catalogChanges struct {
	resources []invalidation.Resource
	sources   []extension.ContributionSource
	servers   []mcpserver.ID
}

func (c *catalogChanges) add(resources ...invalidation.Resource) {
	for _, resource := range resources {
		if !slices.Contains(c.resources, resource) {
			c.resources = append(c.resources, resource)
		}
	}
}

func (c catalogChanges) publish(notify invalidation.Publish) {
	for _, resource := range c.resources {
		notice := invalidation.Notice{Resource: resource}
		if resource == invalidation.Plugins {
			notice.ChangedSources = c.sources
		}
		notify(notice)
	}
	if len(c.servers) != 0 {
		notify(invalidation.ForMCP(c.servers...))
	}
}

// Disabled installations still declare roles and composition slots.
func presenceChanges(release plugin.Release) catalogChanges {
	var changes catalogChanges
	changes.add(invalidation.Plugins)
	d := release.Declaration()
	if len(d.Contributions)+len(d.Points)+len(d.PointValues) > 0 {
		changes.add(invalidation.Bindings)
	}
	return changes
}

func (b *Bindings) installationChanges(ctx context.Context, before, after plugin.Snapshot, servers []mcpserver.ID) (catalogChanges, error) {
	var changes catalogChanges
	changes.add(invalidation.Plugins)
	replaced := before.Selected.Digest() != after.Selected.Digest()
	if replaced || before.Installation.Enabled() != after.Installation.Enabled() {
		for _, snapshot := range []plugin.Snapshot{before, after} {
			changes.add(presenceChanges(snapshot.Selected).resources...)
			if snapshot.Installation.Enabled() && len(snapshot.Selected.Declaration().Components) != 0 {
				changes.add(invalidation.Components)
			}
		}
	}
	previous, err := before.Installation.EnabledSkills(before.Selected)
	if err != nil {
		return catalogChanges{}, err
	}
	current, err := after.Installation.EnabledSkills(after.Selected)
	if err != nil {
		return catalogChanges{}, err
	}
	if !slices.Equal(previous, current) || replaced && len(current) > 0 {
		changes.add(invalidation.Skills, invalidation.Tools)
	}
	if len(servers) == 0 {
		return changes, nil
	}

	changes.servers = servers
	if replaced {
		changes.add(invalidation.Approvals)
	}

	// A configured server can invalidate a selected catalog even if the
	// selection itself has not changed. Unselected candidates affect only bindings.
	choices, err := b.selections.List(ctx)
	if err != nil {
		return catalogChanges{}, err
	}
	for i, snapshot := range []plugin.Snapshot{before, after} {
		for _, contribution := range snapshot.Selected.Declaration().Contributions {
			if !snapshot.Installation.ServerEnabled(contribution.Server) ||
				!slices.ContainsFunc(servers, func(id mcpserver.ID) bool { return id.Name() == contribution.Server }) {
				continue
			}
			// Only the original endpoints can have existing subscribers.
			if i == 0 {
				changes.sources = append(changes.sources, extension.ContributionSource{
					InstallationID: snapshot.Installation.ID().String(),
					Release:        snapshot.Selected.Digest().String(),
					Contribution:   contribution.ID.String(),
				})
			}
			if before.Installation.ServerEnabled(contribution.Server) != after.Installation.ServerEnabled(contribution.Server) {
				changes.add(invalidation.Bindings)
			}
			for _, choice := range choices {
				record := choice.Snapshot()
				if record.Matches(snapshot, contribution) {
					changes.add(b.selectionResources(record.Role)...)
				}
			}
		}
	}
	return changes, nil
}
