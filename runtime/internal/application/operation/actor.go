package operation

import (
	"context"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/project"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type Actor struct {
	installation    identity.InstallationID
	release         framevalue.Digest
	authority       framevalue.Digest
	server          mcpserver.ServerName
	bindings        *plugin.RequiredBindings
	backgroundGrant plugin.ContributionID
	noCallbacks     bool
	background      *project.BackgroundEvent
}

func NewActor(installation, release, authority, server string) (Actor, error) {
	id, err := identity.ParseInstallation(installation)
	if err != nil {
		return Actor{}, err
	}
	digest, err := framevalue.ParseDigest(release)
	if err != nil {
		return Actor{}, err
	}
	name, err := mcpserver.ParseServerName(server)
	if err != nil {
		return Actor{}, err
	}
	admitted, err := framevalue.ParseDigest(authority)
	if err != nil {
		return Actor{}, err
	}
	return Actor{installation: id, release: digest, authority: admitted, server: name}, nil
}

func (a Actor) InstallationID() identity.InstallationID { return a.installation }
func (a Actor) Release() framevalue.Digest              { return a.release }
func (a Actor) Server() mcpserver.ServerName            { return a.server }
func (a Actor) Authority() framevalue.Digest            { return a.authority }

func (a Actor) WithBindings(bindings *plugin.RequiredBindings) Actor {
	a.bindings = bindings
	return a
}

func (a Actor) WithoutCallbacks() Actor {
	a.noCallbacks = true
	return a
}

func (a Actor) AllowsCallbacks() bool { return !a.noCallbacks }

func (a Actor) WithBackgroundGrant(contribution plugin.ContributionID) Actor {
	a.backgroundGrant = contribution
	return a
}

func (a Actor) AllowsBackground() bool { return a.backgroundGrant != "" }

func (a Actor) WithBackground(source project.BackgroundEvent) Actor {
	a.background = &source
	return a
}

func (a Actor) Background() (project.BackgroundSource, bool) {
	if a.background == nil {
		return project.BackgroundSource{}, false
	}
	return project.BackgroundSource{
		BackgroundEvent: *a.background,
		ContributionSource: extension.ContributionSource{
			InstallationID: a.installation.String(),
			Release:        a.release.String(),
			Contribution:   a.backgroundGrant.String(),
		},
	}, true
}

func (a Actor) Allows(provider plugin.Dependency, contribution plugin.ContributionID, contract framevalue.JSON) bool {
	return a.bindings.Allows(provider, contribution, contract)
}

func (a Actor) Validate() error {
	_, err := NewActor(a.installation.String(), a.release.String(), a.authority.String(), a.server.String())
	return err
}

type actorKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

func ActorFrom(ctx context.Context) (Actor, bool) {
	actor, found := ctx.Value(actorKey{}).(Actor)
	return actor, found
}

func DetachActor(ctx context.Context) (context.Context, *Actor) {
	actor, found := ActorFrom(ctx)
	if !found {
		return ctx, nil
	}
	return context.WithValue(ctx, actorKey{}, nil), &actor
}

func ScopedKey(ctx context.Context, key string) string {
	actor, found := ActorFrom(ctx)
	if key == "" || !found {
		return key
	}
	return scopedIdentity(actor.installation.String(), key)
}
