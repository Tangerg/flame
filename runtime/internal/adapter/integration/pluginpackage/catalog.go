package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	"github.com/Tangerg/frame/runtime/distribution"
)

type catalogs struct {
	client   releasecatalog.Client
	remotes  map[string]string
	bundled  map[string]*bool
	releases *Releases
}

func (r *Releases) Catalogs(client releasecatalog.Client, remotes map[string]string, bundled map[string]*bool) plugins.Catalogs {
	return catalogs{client: client, remotes: remotes, bundled: bundled, releases: r}
}

func (c catalogs) Trusted(id string) bool {
	if id == releasecatalog.Distribution {
		return len(c.bundled) > 0
	}
	return c.remotes[id] != ""
}

type published struct {
	plugins.CatalogEntry
	directory string
	remote    *releasecatalog.Entry
}

func (c catalogs) Entries(ctx context.Context, id string) ([]plugins.CatalogEntry, error) {
	ids := []string{id}
	if id == "" {
		ids = slices.Sorted(maps.Keys(c.remotes))
		if len(c.bundled) > 0 {
			ids = append(ids, releasecatalog.Distribution)
		}
	}
	var entries []plugins.CatalogEntry
	for _, catalog := range ids {
		releases, err := c.read(ctx, catalog)
		if err != nil {
			return nil, err
		}
		for _, published := range releases {
			entries = append(entries, published.CatalogEntry)
		}
	}
	return entries, nil
}

func (c catalogs) read(ctx context.Context, id string) ([]published, error) {
	if !c.Trusted(id) {
		return nil, plugin.ErrUntrusted
	}
	var entries []published
	if id == releasecatalog.Distribution {
		for _, name := range slices.Sorted(maps.Keys(c.bundled)) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !filepath.IsLocal(name) || filepath.Base(name) != name {
				return nil, plugin.ErrUntrusted
			}
			dir := filepath.Join(c.releases.deployment.PluginDirectory(), name)
			manifest, err := distribution.ReadSourceManifest(filepath.Join(dir, distribution.ManifestName), maxManifestBytes)
			if err != nil {
				return nil, err
			}
			digest, err := manifest.Identity()
			if err != nil {
				return nil, err
			}
			source := plugins.DistributionSource(manifest.Package, digest)
			entries = append(entries, published{CatalogEntry: plugins.CatalogEntry{Source: source, Name: manifest.Package, Version: manifest.Version}, directory: dir})
		}
		return entries, nil
	}
	index, err := c.client.Read(ctx, c.remotes[id])
	if err != nil {
		return nil, err
	}
	for _, release := range index.Search("") {
		if release.OS != "" && (release.OS != runtime.GOOS || release.Arch != runtime.GOARCH) {
			continue
		}
		source := plugin.PackageSource{CatalogID: id, EntryID: release.Digest.String(), SHA256: release.ArchiveSHA256}
		entries = append(entries, published{CatalogEntry: plugins.CatalogEntry{Source: source, Name: release.Package, Version: release.Version, Description: release.Description}, remote: &release})
	}
	return entries, nil
}

func (c catalogs) Acquire(ctx context.Context, input plugins.PackageInput) (plugins.Candidate, error) {
	source := input.Source
	if err := source.Validate(); err != nil {
		return nil, err
	}
	if source.Ref != "" {
		return c.archive(ctx, input, nil)
	}
	entries, err := c.read(ctx, source.CatalogID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", plugin.ErrUntrusted, err)
	}
	for _, entry := range entries {
		if entry.Source != source {
			continue
		}
		if entry.remote != nil {
			return c.archive(ctx, input, entry.remote)
		}
		candidate, err := c.releases.Materialize(ctx, entry.directory)
		if err != nil {
			return nil, err
		}
		if candidate.Release().Digest() != source.SHA256 {
			return nil, errors.Join(plugin.ErrUntrusted, candidate.Discard(ctx))
		}
		return candidate, nil
	}
	return nil, plugin.ErrUntrusted
}

func (c catalogs) archive(ctx context.Context, input plugins.PackageInput, entry *releasecatalog.Entry) (candidate plugins.Candidate, err error) {
	file, err := os.CreateTemp("", "flame-package-*.zip")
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
	if entry != nil {
		err = c.client.Download(ctx, entry.ArchiveURL, entry.ArchiveSHA256, file)
	} else {
		_, err = file.Write(input.Archive)
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	return c.releases.capture(ctx, path, false, &input.Source.SHA256, entry)
}
