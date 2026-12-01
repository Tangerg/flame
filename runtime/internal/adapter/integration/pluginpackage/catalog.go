package pluginpackage

import (
	"context"
	"errors"
	"os"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/releasecatalog"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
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
	return r.releases.capture(ctx, path, false, &entry)
}
