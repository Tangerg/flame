package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/releasecatalog"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

type RemoteCatalog struct {
	releasecatalog.Client
	releases *Releases
}

func (r *Releases) Remote(client releasecatalog.Client) RemoteCatalog {
	return RemoteCatalog{Client: client, releases: r}
}

func (r RemoteCatalog) Fetch(ctx context.Context, entry releasecatalog.Entry) (candidate plugins.Candidate, err error) {
	file, err := os.CreateTemp("", "flame-followed-release-*.zip")
	if err != nil {
		return nil, err
	}
	path := file.Name()
	defer func() {
		if cleanup := os.Remove(path); cleanup != nil {
			err = errors.Join(err, cleanup)
			if candidate != nil {
				err = errors.Join(err, candidate.Discard(ctx))
				candidate = nil
			}
		}
	}()
	download := r.Download(ctx, entry.ArchiveURL, entry.ArchiveSHA256, file)
	if err := errors.Join(download, file.Close()); err != nil {
		return nil, err
	}
	lease, err := r.releases.content.ImportArchive(ctx, path, entry.ArchiveSHA256)
	if err != nil {
		return nil, packageInputError(err)
	}
	candidate, err = r.releases.materializeLease(ctx, lease)
	if err != nil {
		return nil, err
	}
	release := candidate.Release()
	if release.Digest() != entry.Digest || release.Name() != entry.Package || release.Version() != entry.Version {
		return nil, errors.Join(fmt.Errorf("%w: archive differs from the catalog release", plugin.ErrInvalid), candidate.Discard(ctx))
	}
	return candidate, nil
}
