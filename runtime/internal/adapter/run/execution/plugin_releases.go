package execution

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (i *InteractionExecutor) UseOwner() framehost.UseOwner {
	return framehost.UseOwner{ID: "flame.executions", Held: i.heldReleases}
}

func (i *InteractionExecutor) heldReleases(ctx context.Context, id frame.InstallationID) ([]framevalue.Digest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	held := i.config.CallComposition.HeldDependencies()
	for _, session := range i.sessions.snapshot() {
		held = append(held, session.pluginReleases()...)
	}
	var releases []framevalue.Digest
	for _, release := range held {
		if release.InstallationID.Host() == id {
			releases = append(releases, release.Digest)
		}
	}
	return releases, nil
}

// pluginReleases are the releases that the execution was given. The provider of
// its model is none of them: each call finds the current one.
func (i *interactionSession) pluginReleases() []plugin.Dependency {
	var releases []plugin.Dependency
	for _, source := range i.composition.sources() {
		releases = append(releases, source.Dependency())
	}
	i.state.mu.Lock()
	deployments := i.state.deployments
	i.state.mu.Unlock()
	if deployments != nil {
		for _, group := range deployments.toolGroups {
			releases = append(releases, group.manifest.Plugins...)
		}
	}
	return plugin.CompactDependencies(releases)
}

func (i *InteractionExecutor) publishInteraction(ctx context.Context, session *interactionSession) error {
	releases := session.pluginReleases()
	return i.config.Framework.Admission().Admit(ctx, func(ctx context.Context) error {
		if err := plugins.RequireReleasesUnder(ctx, i.config.Framework, releases); err != nil {
			return err
		}
		return i.sessions.register(session)
	})
}
