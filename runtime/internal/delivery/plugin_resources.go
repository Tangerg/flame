package delivery

import (
	"context"
	"errors"
	"mime"
	"path"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const assetPrefix = "asset."

type assetSource struct {
	Asset  protocol.PluginAssetRequest `json:"asset"`
	Proof  string                      `json:"proof"`
	Digest string                      `json:"digest"`
}

func (s *Handler) componentAsset(ctx context.Context, in protocol.PluginAssetRequest) (plugins.ComponentAsset, error) {
	var empty plugins.ComponentAsset
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return empty, err
	}
	component, err := plugin.ParseContributionID(in.ComponentID)
	if err != nil {
		return empty, protocol.InvalidParameters(err)
	}
	credentials := pluginbrowser.FromContext(ctx)
	if _, preparing := credentials.Preparation(); preparing {
		err = s.pluginBrowser.AuthorizeModule(ctx, pluginbrowser.Asset{Installation: id, Digest: digest, Component: component, Path: in.Path})
		if errors.Is(err, plugin.ErrAssetForbidden) {
			return empty, protocol.ErrAssetForbidden
		}
		if err != nil {
			return empty, err
		}
	} else {
		binding, ok := operation.ComponentFrom(ctx)
		if !ok || binding.Installation != id || binding.Digest != digest || binding.Component != component {
			return empty, protocol.ErrAssetForbidden
		}
	}
	asset, err := s.plugins.Asset(ctx, id, digest, component, in.Path)
	switch {
	case errors.Is(err, plugin.ErrStale):
		return empty, protocol.ErrBindingStale
	case errors.Is(err, plugin.ErrNotFound), errors.Is(err, plugin.ErrUnavailable), errors.Is(err, plugin.ErrDisabled):
		return empty, protocol.ErrReleaseUnavailable
	case errors.Is(err, plugin.ErrAssetForbidden):
		return empty, protocol.ErrAssetForbidden
	default:
		return asset, err
	}
}

func (s *Handler) ReadPluginAsset(ctx context.Context, in protocol.PluginAssetRequest) (*protocol.Content, error) {
	asset, err := s.componentAsset(ctx, in)
	if err != nil {
		return nil, err
	}
	claim := assetSource{Asset: in, Proof: identity.DigestStrings(pluginbrowser.FromContext(ctx).Use).String(), Digest: asset.Digest.String()}
	ref, err := s.signReference(ctx, assetPrefix, claim)
	if err != nil {
		return nil, err
	}
	return &protocol.Content{Ref: ref, Purpose: protocol.ContentPurpose(asset.Purpose), SHA256: claim.Digest, Bytes: strconv.FormatInt(asset.Bytes, 10), MediaType: assetMediaType(asset.Path), Name: path.Base(asset.Path)}, nil
}

func (s *Handler) readAssetContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	var claim assetSource
	var empty operation.StagedContent
	if !s.openReference(ctx, assetPrefix, ref, &claim) || claim.Proof != identity.DigestStrings(pluginbrowser.FromContext(ctx).Use).String() {
		return empty, ErrContentGone
	}
	asset, err := s.componentAsset(ctx, claim.Asset)
	if errors.Is(err, protocol.ErrBindingStale) || errors.Is(err, protocol.ErrReleaseUnavailable) || errors.Is(err, protocol.ErrAssetForbidden) {
		return empty, ErrContentGone
	}
	if err != nil {
		return empty, err
	}
	if asset.Digest.String() != claim.Digest {
		return empty, ErrContentGone
	}
	data, err := s.plugins.ReadAsset(ctx, asset)
	if errors.Is(err, plugin.ErrStale) {
		return empty, ErrContentGone
	}
	if err != nil {
		return empty, err
	}
	return operation.StagedContent{Ref: ref, Purpose: asset.Purpose, SHA256: claim.Digest, Name: path.Base(asset.Path), MediaType: assetMediaType(asset.Path), Data: data}, nil
}

func (s *Handler) ReadPluginLocale(ctx context.Context, in protocol.ReadPluginLocaleRequest) (*protocol.PluginLocaleCatalog, error) {
	id, digest, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return nil, err
	}
	messages, err := s.plugins.Locale(ctx, id, digest, in.Tag)
	switch {
	case errors.Is(err, plugin.ErrLocaleMissing):
		return nil, protocol.ErrLocaleMissing
	case errors.Is(err, plugin.ErrStale), errors.Is(err, plugin.ErrDisabled), errors.Is(err, plugin.ErrNotFound), errors.Is(err, plugin.ErrUnavailable):
		return nil, protocol.ErrReleaseUnavailable
	case err != nil:
		return nil, err
	}
	return &protocol.PluginLocaleCatalog{Tag: in.Tag, Messages: messages}, nil
}

func assetMediaType(name string) string {
	if mediaType := mime.TypeByExtension(path.Ext(name)); mediaType != "" {
		return mediaType
	}
	return "application/octet-stream"
}
