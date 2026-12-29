package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	"github.com/Tangerg/frame/runtime/distribution"
	frame "github.com/Tangerg/frame/sdk/go"
)

type catalogs struct {
	client   releasecatalog.Client
	remotes  map[string]string
	bundled  plugins.Distribution
	releases *Releases
}

func (r *Releases) Catalogs(client releasecatalog.Client, remotes map[string]string, bundled plugins.Distribution) plugins.Catalogs {
	return catalogs{client: client, remotes: remotes, bundled: bundled, releases: r}
}

func (c catalogs) Trusted(id string) bool {
	if id == releasecatalog.Distribution {
		return len(c.bundled.Packages) > 0
	}
	return c.remotes[id] != ""
}

func ReadDistributionPackage(ctx context.Context, directory string, enabled bool) (plugins.DistributionPackage, error) {
	manifest, err := distribution.ReadSourceManifest(filepath.Join(directory, distribution.ManifestName), maxManifestBytes)
	if err != nil {
		return plugins.DistributionPackage{}, err
	}
	digest, err := manifest.Identity()
	if err != nil {
		return plugins.DistributionPackage{}, err
	}
	label, err := readLabel(ctx, directory)
	if err != nil {
		return plugins.DistributionPackage{}, err
	}
	source := plugins.DistributionSource(manifest.Package, digest)
	entry := plugins.CatalogEntry{Source: source, Name: manifest.Package, Version: manifest.Version, Label: label.Titled(manifest.Package)}
	return plugins.DistributionPackage{Directory: directory, Entry: entry, Enabled: enabled}, nil
}

func readLabel(ctx context.Context, directory string) (_ plugin.Label, err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return plugin.Label{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	source, err := readAuthored(ctx, authoredFiles(root))
	return source.label(), err
}

func (c catalogs) DistributionTarget(name string) (plugins.CatalogEntry, bool) {
	item, ok := c.bundled.Find(name)
	return item.Entry, ok
}

type published struct {
	plugins.CatalogEntry
	bundled *plugins.DistributionPackage
	remote  *releasecatalog.Entry
}

func (c catalogs) Entries(ctx context.Context, id string) ([]plugins.CatalogEntry, error) {
	ids := []string{id}
	if id == "" {
		ids = slices.Sorted(maps.Keys(c.remotes))
		if len(c.bundled.Packages) > 0 {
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
		for _, item := range c.bundled.Packages {
			entries = append(entries, published{CatalogEntry: item.Entry, bundled: &item})
		}
		return entries, nil
	}
	index, err := c.client.Read(ctx, c.remotes[id])
	if err != nil {
		if frame.ContextError(ctx) != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", plugin.ErrCatalog, err)
	}
	for _, release := range index.Entries() {
		if release.OS != "" && (release.OS != runtime.GOOS || release.Arch != runtime.GOARCH) {
			continue
		}
		source := plugin.PackageSource{CatalogID: id, EntryID: release.Digest.String(), SHA256: release.ArchiveSHA256}
		label := plugin.Label{
			Title: release.Title, Description: release.Description,
			LocalizedTitles: release.LocalizedTitles, LocalizedDescriptions: release.LocalizedDescriptions,
		}
		entries = append(entries, published{CatalogEntry: plugins.CatalogEntry{Source: source, Name: release.Package, Version: release.Version, Label: label.Titled(release.Package)}, remote: &release})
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
		return nil, err
	}
	for _, entry := range entries {
		if entry.Source != source {
			continue
		}
		if entry.remote != nil {
			return c.archive(ctx, input, entry.remote)
		}
		return entry.bundled.Acquire(ctx, c.releases)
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
		err = c.download(ctx, *entry, file)
	} else {
		_, err = file.Write(input.Archive)
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	return c.releases.capture(ctx, path, false, &input.Source.SHA256, entry)
}

func (c catalogs) download(ctx context.Context, entry releasecatalog.Entry, destination io.Writer) error {
	err := c.client.Download(ctx, entry.ArchiveURL, entry.ArchiveSHA256, destination)
	switch {
	case err == nil || frame.ContextError(ctx) != nil:
		return err
	case errors.Is(err, releasecatalog.ErrArchive):
		return plugin.Refuse(err)
	case errors.Is(err, releasecatalog.ErrUnreachable):
		return fmt.Errorf("%w: %w", plugin.ErrCatalog, err)
	default:
		return err
	}
}
