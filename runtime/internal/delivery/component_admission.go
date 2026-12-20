package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framehost "github.com/Tangerg/frame/sdk/go/host"
)

// Transport metadata is the only source of a browser credential. An
// unrecognized or expired use must never drop through to owner authority.
func (e *Endpoint) authorizeBrowser(ctx context.Context, name Name, params any) (context.Context, error) {
	credentials := pluginbrowser.FromContext(ctx)
	if credentials == (pluginbrowser.Credentials{}) && name != HostAcquire && name != HostSeal && name != HostOpenRealm {
		return ctx, nil
	}
	if _, managed := operation.ActorFrom(ctx); managed {
		return nil, protocol.ErrForbidden
	}
	switch in := params.(type) {
	case protocol.OpenRealmRequest:
		if credentials != (pluginbrowser.Credentials{}) {
			return nil, protocol.ErrRealmInvalid
		}
		return ctx, nil
	case protocol.AcquireComponentRequest:
		return ctx, browserError(e.target.pluginBrowser.Authenticate(ctx, framehost.RealmID(in.RealmID)))
	case protocol.SealRealmRequest:
		return ctx, browserError(e.target.pluginBrowser.Authenticate(ctx, framehost.RealmID(in.RealmID)))
	}
	if _, preparing := credentials.Preparation(); preparing && name == PluginsAsset {
		return ctx, nil
	}
	if credentials.Realm == "" || credentials.Use == "" {
		return nil, protocol.ErrForbidden
	}
	ctx, err := e.BindBrowser(ctx)
	if err != nil {
		if errors.Is(err, plugin.ErrStale) || errors.Is(err, pluginbrowser.ErrRealm) {
			switch name {
			case PluginsAsset, PluginsCall, PluginsStream:
				return nil, protocol.ErrBindingStale
			}
			return nil, protocol.ErrForbidden
		}
		return nil, err
	}
	binding, ok := operation.ComponentFrom(ctx)
	if !ok {
		return nil, protocol.ErrForbidden
	}
	switch in := params.(type) {
	case protocol.ReadPluginLocaleRequest:
		if in.InstallationID != binding.Installation.String() || in.Release != binding.Digest.String() {
			return nil, protocol.ErrForbidden
		}
	case protocol.CallPluginRequest:
		if binding.Contribution != "" && (in.Source.InstallationID != binding.Installation.String() || in.Source.Release != binding.Digest.String() || in.Source.ContributionID != binding.Contribution.String()) {
			return nil, protocol.ErrAudienceForbidden
		}
	}
	return ctx, nil
}

// BindBrowser resolves a Use once, before checking the caller's scope. Realm
// control and module preparation run as their authenticated host, before use.
func (e *Endpoint) BindBrowser(ctx context.Context) (context.Context, error) {
	if _, bound := operation.ComponentFrom(ctx); bound {
		return ctx, nil
	}
	credentials := pluginbrowser.FromContext(ctx)
	if _, preparing := credentials.Preparation(); credentials.Use == "" || preparing {
		return ctx, nil
	}
	if _, managed := operation.ActorFrom(ctx); managed || credentials.Realm == "" {
		return nil, protocol.ErrForbidden
	}
	binding, err := e.target.pluginBrowser.Use(ctx, credentials.Use)
	if err != nil {
		return nil, err
	}
	return operation.WithComponent(ctx, binding), nil
}
