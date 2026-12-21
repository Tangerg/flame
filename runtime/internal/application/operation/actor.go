package operation

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type Actor struct {
	installation    identity.InstallationID
	release         framevalue.Digest
	authority       framevalue.Digest
	server          mcpserver.ServerName
	export          string
	exportContract  string
	exportDigest    framevalue.Digest
	backgroundGrant plugin.ContributionID
	contract        string
	contractDigest  framevalue.Digest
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

// A backend is one principal even when it serves several exports. Keep
// the exact active export for attribution without giving it a background grant.
func (a Actor) WithExport(name, contract string, digest framevalue.Digest) Actor {
	a.export, a.exportContract, a.exportDigest = name, contract, digest
	return a
}

func (a Actor) Source() (name, contract, digest string) {
	if a.export != "" {
		return a.export, a.exportContract, a.exportDigest.String()
	}
	return a.backgroundGrant.String(), a.contract, a.contractDigest.String()
}

func (a Actor) WithBackgroundGrant(contribution plugin.ContributionID, contract string, digest framevalue.Digest) Actor {
	a.contract, a.contractDigest = contract, digest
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
		Contract:        a.contract, ContractDigest: a.contractDigest.String(),
		ContributionSource: extension.ContributionSource{
			InstallationID: a.installation.String(),
			Release:        a.release.String(),
			Contribution:   a.backgroundGrant.String(),
		},
	}, true
}

func (a Actor) CheckInstallation(s plugin.Snapshot) error {
	installation := s.Installation
	if installation.ID() != a.installation || s.Selected.Digest() != a.release || !installation.ServerEnabled(a.server) || installation.ServerAuthority(a.server) != a.authority {
		return plugin.ErrStale
	}
	_, err := installation.ServerSource(s.Selected, a.server)
	return err
}

func (a Actor) Validate() error {
	_, err := NewActor(a.installation.String(), a.release.String(), a.authority.String(), a.server.String())
	return err
}

type actorKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	// A call back from a granted backend carries that backend's authority.
	// The browser use that initiated the parent call cannot be re-delegated.
	return context.WithValue(pluginbrowser.WithCredentials(ctx, pluginbrowser.Credentials{}), actorKey{}, actor)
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

// Renewing a Use or reconnecting a Realm preserves the exact source.
func WithComponent(ctx context.Context, binding pluginbrowser.Binding) context.Context {
	return context.WithValue(ctx, actorKey{}, binding)
}

func ComponentFrom(ctx context.Context) (pluginbrowser.Binding, bool) {
	value, found := ctx.Value(actorKey{}).(pluginbrowser.Binding)
	return value, found
}

// ComponentKey identifies a receipt domain. Its inputs confer no authority.
func ComponentKey(installation, release, component, contextDigest, key string) string {
	return "component " + scopedIdentity(identity.DigestStrings(installation, release, component, contextDigest).String(), key)
}

func ScopedKey(ctx context.Context, key string) string {
	if grant := GrantFrom(ctx); grant != nil && key != "" {
		return "reader " + scopedIdentity(grant.scope, key)
	}
	if b, ok := ComponentFrom(ctx); ok && key != "" {
		return ComponentKey(b.Installation.String(), b.Digest.String(), b.Component.String(), b.ContextDigest, key)
	}
	actor, found := ActorFrom(ctx)
	if key == "" || !found {
		return key
	}
	// A caller may choose any public key, including the digest of a delegated
	// key. The space separates this storage namespace from all public keys.
	// A grant refresh may change authority without changing the source.
	owner := actor.installation.String() + "\x00" + actor.release.String() + "\x00" + actor.server.String()
	return "delegated " + scopedIdentity(owner, key)
}
