package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/packages/go-sdk/capture"
	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/releasecatalog"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/frame"
	"github.com/Tangerg/frame/distribution"
	framehost "github.com/Tangerg/frame/host"
	framevalue "github.com/Tangerg/frame/value"
	"github.com/samber/lo"
)

const maxPackageBytes int64 = 128 << 20
const maxManifestBytes int64 = 4 << 20

const (
	mcpManifestFile = "mcp.json"
)

var errResourceLimit = errors.New("pluginpackage: resource limit exceeded")

type releaseCatalog interface {
	Get(context.Context, framevalue.Digest) (plugin.Release, error)
}

type Releases struct {
	content       distribution.Store
	dataDirectory string
	catalog       releaseCatalog
	deployment    localruntime.Distribution
	hasQuery      func(string) bool
}

func New(content distribution.Store, dataDirectory string, catalog releaseCatalog, deployment localruntime.Distribution, hasQuery func(string) bool) (*Releases, error) {
	if !content.Valid() || lo.IsNil(catalog) || !filepath.IsAbs(dataDirectory) || hasQuery == nil {
		return nil, errors.New("pluginpackage: content store, absolute data directory, release catalog and Runtime query registry are required")
	}
	if deployment.Directory() == "" {
		return nil, errors.New("pluginpackage: runtime distribution is required")
	}
	for len(dataDirectory) > 0 && os.IsPathSeparator(dataDirectory[len(dataDirectory)-1]) {
		dataDirectory = dataDirectory[:len(dataDirectory)-1]
	}
	parentPath, namespace := filepath.Split(dataDirectory)
	if namespace == "" || namespace == "." || namespace == ".." {
		return nil, errors.New("pluginpackage: data directory requires a named namespace")
	}
	// Cleaning before resolution changes symlink/.. traversal; resolving the
	// namespace itself would grant authority through its redirection.
	parent, err := filesystem.CanonicalPath(parentPath)
	if err != nil {
		return nil, fmt.Errorf("pluginpackage: resolve data directory parent: %w", err)
	}
	return &Releases{content: content, dataDirectory: filepath.Join(parent, namespace), catalog: catalog, deployment: deployment, hasQuery: hasQuery}, nil
}

func (r *Releases) Root(digest framevalue.Digest) (string, error) {
	if err := digest.Validate(); err != nil {
		return "", errors.Join(plugin.ErrInvalid, err)
	}
	return r.content.Path(digest)
}

type Candidate struct {
	releases *Releases
	lease    distribution.Lease
	release  plugin.Release
}

func (c *Candidate) Release() plugin.Release { return c.release }

func (c *Candidate) Close() error { return c.lease.Close() }

func (c *Candidate) Discard(ctx context.Context) error {
	return c.releases.discardCandidate(ctx, c.lease, c.release.Digest())
}

func (r *Releases) discardCandidate(ctx context.Context, lease distribution.Lease, digest framevalue.Digest) error {
	if err := lease.Close(); err != nil {
		return err
	}
	return r.Reclaim(context.WithoutCancel(ctx), digest)
}

func (r *Releases) Materialize(ctx context.Context, source string) (plugins.Candidate, error) {
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(source) {
		return nil, fmt.Errorf("%w: source must be an absolute Runtime path", plugin.ErrInvalid)
	}
	info, err := os.Lstat(source)
	if err != nil {
		return nil, err
	}
	switch {
	case info.IsDir():
		return r.capture(ctx, source, true, nil)
	case info.Mode().IsRegular():
		return r.capture(ctx, source, false, nil)
	default:
		return nil, fmt.Errorf("%w: package source must be a directory or regular archive: %w", plugin.ErrInvalid, filesystem.ErrNotRegular)
	}
}

func (r *Releases) capture(ctx context.Context, source string, directory bool, entry *releasecatalog.Entry) (plugins.Candidate, error) {
	var release plugin.Release
	inspect := func(ctx context.Context, neutral distribution.Release, files fs.FS) error {
		if entry != nil && (entry.Digest != neutral.Digest || entry.Package != neutral.Manifest.Package || entry.Version != neutral.Manifest.Version) {
			return fmt.Errorf("%w: archive differs from the catalog release", plugin.ErrInvalid)
		}
		root := capturedFiles(files)
		var err error
		release, err = r.catalog.Get(ctx, neutral.Digest)
		if errors.Is(err, plugin.ErrNotFound) {
			release, err = parse(ctx, root, neutral.Digest, r.hasQuery)
		}
		if err != nil {
			return err
		}
		if release.Name() != neutral.Manifest.Package || release.Version() != neutral.Manifest.Version {
			return fmt.Errorf("%w: Flame metadata disagrees with its neutral manifest", plugin.ErrInvalid)
		}
		return validateProjection(ctx, root, release, neutral.Manifest)
	}
	var lease distribution.Lease
	var err error
	if directory {
		lease, err = r.content.ImportDirectory(ctx, source, inspect)
	} else {
		var pin *framevalue.Digest
		if entry != nil {
			pin = &entry.ArchiveSHA256
		}
		lease, err = r.content.ImportArchive(ctx, source, pin, inspect)
	}
	if err != nil {
		return nil, packageInputError(err)
	}
	return &Candidate{releases: r, lease: lease, release: release}, nil
}

func (r *Releases) Sweep(ctx context.Context) error {
	digests, err := r.content.Digests(ctx)
	if err != nil {
		return err
	}
	return r.Reclaim(ctx, digests...)
}

func (r *Releases) Reclaim(ctx context.Context, digests ...framevalue.Digest) error {
	var failures []error
	for _, digest := range digests {
		if err := frame.ContextError(ctx); err != nil {
			failures = append(failures, err)
			break
		}
		if err := r.content.Remove(ctx, digest); err != nil && !errors.Is(err, framehost.ErrInUse) {
			failures = append(failures, fmt.Errorf("remove release %s: %w", digest, err))
			if errors.Is(err, ctx.Err()) {
				break
			}
		}
	}
	return errors.Join(failures...)
}

func (r *Releases) readResource(ctx context.Context, installation plugin.Installation, name string, limit int64) (_ []byte, err error) {
	if !plugin.ValidResourcePath(name) {
		return nil, fmt.Errorf("%w: invalid resource path", plugin.ErrInvalid)
	}
	lease, err := r.content.Acquire(ctx, installation.Selected())
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	for _, artifact := range lease.Snapshot().Manifest.Artifacts {
		if artifact.Path == name && artifact.Size > limit {
			return nil, errResourceLimit
		}
	}
	content, err := lease.Read(ctx, name)
	if errors.Is(err, distribution.ErrCapacity) {
		return nil, errors.Join(errResourceLimit, err)
	}
	return content, err
}

func (r *Releases) ReadResource(ctx context.Context, installation plugin.Installation, name string) ([]byte, error) {
	body, err := r.readResource(ctx, installation, name, maxPackageBytes)
	if err != nil && !errors.Is(err, plugin.ErrInvalid) && frame.ContextError(ctx) == nil {
		return nil, errors.Join(plugin.ErrUnavailable, err)
	}
	return body, err
}

func packageInputError(err error) error {
	if errors.Is(err, distribution.ErrInvalid) || errors.Is(err, distribution.ErrIntegrity) || errors.Is(err, distribution.ErrCapacity) || errors.Is(err, filesystem.ErrFileTooLarge) || errors.Is(err, filesystem.ErrNotRegular) || errors.Is(err, os.ErrNotExist) {
		return errors.Join(plugin.ErrInvalid, err)
	}
	return err
}

func read(ctx context.Context, root packageFiles, name string, limit int64) (body []byte, err error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return nil, cause
	}
	file, err := root.openRegular(name, limit)
	if err != nil {
		if errors.Is(err, filesystem.ErrFileTooLarge) {
			return nil, errors.Join(errResourceLimit, err)
		}
		return nil, err
	}
	defer func() {
		err = errors.Join(err, file.Close())
		if err != nil {
			body = nil
		}
	}()
	contextReader, err := capture.NewReader(ctx, file)
	if err != nil {
		return nil, err
	}
	body, err = io.ReadAll(io.LimitReader(contextReader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errResourceLimit
	}
	return body, frame.ContextError(ctx)
}
