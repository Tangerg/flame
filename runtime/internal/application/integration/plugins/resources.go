package plugins

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ComponentAsset struct {
	plugin.Asset
	installation plugin.Installation
}

func (c *Coordinator) Asset(ctx context.Context, id identity.InstallationID, digest framevalue.Digest, component plugin.ContributionID, resource string) (ComponentAsset, error) {
	var result ComponentAsset
	if !plugin.ValidResourcePath(resource) || !strings.HasPrefix(resource, plugin.Namespace+"/") {
		return result, plugin.ErrAssetForbidden
	}
	err := c.framework.host.Admission().Admit(ctx, func(ctx context.Context) error {
		snapshot, err := c.installationSnapshot(ctx, id)
		if err != nil {
			return err
		}
		if _, err := snapshot.Installation.AuthorizeComponent(snapshot.Selected, digest, component); err != nil {
			return err
		}
		asset, found := snapshot.Selected.Asset(component, resource)
		if !found {
			return plugin.ErrAssetForbidden
		}
		result = ComponentAsset{Asset: asset, installation: snapshot.Installation}
		return nil
	})
	return result, err
}

func (c *Coordinator) ReadAsset(ctx context.Context, asset ComponentAsset) ([]byte, error) {
	return c.packages.ReadResource(ctx, asset.installation, asset.Path)
}

func (c *Coordinator) Locale(ctx context.Context, id identity.InstallationID, digest framevalue.Digest, tag string) (map[string]string, error) {
	var installation plugin.Installation
	var locale plugin.Locale
	err := c.framework.host.Admission().Admit(ctx, func(ctx context.Context) error {
		snapshot, err := c.installationSnapshot(ctx, id)
		if err != nil {
			return err
		}
		locale, err = snapshot.Installation.AuthorizeLocale(snapshot.Selected, digest, tag)
		if err != nil {
			return err
		}
		installation = snapshot.Installation
		return nil
	})
	if err != nil {
		return nil, err
	}
	return c.packages.ReadLocale(ctx, installation, locale)
}
