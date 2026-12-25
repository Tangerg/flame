package pluginpackage

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"

	"github.com/Tangerg/frame/runtime/distribution"
	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func parse(ctx context.Context, root packageFiles, neutral distribution.Release, hasQuery func(string) bool) (plugin.Release, error) {
	declaration, err := readDeclaration(ctx, root, hasQuery)
	if err != nil {
		return plugin.Release{}, err
	}

	// Only assets reachable through an admitted component or locale are public.
	// The release inventory owns the size and digest, including shared modules.
	add := func(name, purpose, component string) error {
		file, ok := neutral.Manifest.Artifact(name)
		if !ok || file.Executable {
			return fmt.Errorf("%w: invalid asset %q", plugin.ErrInvalid, name)
		}
		declaration.Assets = append(declaration.Assets, plugin.Asset{Path: name, Purpose: purpose, ComponentID: component, Bytes: file.Size, Digest: file.Digest})
		return nil
	}
	for _, component := range declaration.Components {
		id := component.ID.String()
		if err := add(component.Entry, "module", id); err != nil {
			return plugin.Release{}, err
		}
		for _, local := range component.Module.Local {
			if err := add(path.Join(path.Dir(component.Entry), local), "module", id); err != nil {
				return plugin.Release{}, err
			}
		}
	}
	for _, locale := range declaration.Locales {
		if err := add(locale.Entry, "locale", ""); err != nil {
			return plugin.Release{}, err
		}
	}
	for index, server := range declaration.Servers {
		unit, _ := neutral.Manifest.Unit(plugins.BackendUnit(server.Name))
		for _, variant := range unit.Variants {
			declaration.Servers[index].Targets = append(declaration.Servers[index].Targets, plugin.Target{OS: variant.OS, Arch: variant.Arch})
		}
	}
	return plugin.NewRelease(neutral.Digest, declaration)
}

func readDeclaration(ctx context.Context, root packageFiles, hasQuery func(string) bool) (plugin.Declaration, error) {
	builder, err := parseMetadata(ctx, root, hasQuery)
	if err != nil {
		return plugin.Declaration{}, err
	}
	declaration, err := builder.Declaration()
	if err != nil {
		return plugin.Declaration{}, err
	}
	for i, component := range declaration.Components {
		module, err := loadComponentModule(ctx, root, component)
		if err != nil {
			return plugin.Declaration{}, err
		}
		declaration.Components[i].Module = module
	}
	return declaration, nil
}

// ReadLabel reads only what a package calls itself.
func ReadLabel(ctx context.Context, directory string) (label plugin.Label, err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return plugin.Label{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	files := authoredFiles(root)
	manifest, release, err := readManifest(ctx, files)
	if err != nil {
		return plugin.Label{}, err
	}
	loadDeclaration(ctx, manifest, release, declarationResources{root: files})
	return release.Label(), nil
}

func readManifest(ctx context.Context, root packageFiles) (packagefile.Manifest, *plugin.Builder, error) {
	body, err := read(ctx, root, packagefile.ManifestName, maxManifestBytes)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errResourceLimit) {
			return packagefile.Manifest{}, nil, fmt.Errorf("%w: manifest: %w", plugin.ErrInvalid, err)
		}
		return packagefile.Manifest{}, nil, fmt.Errorf("pluginpackage: read manifest: %w", err)
	}
	manifest, err := packagefile.ParseManifest(body)
	if err != nil {
		return packagefile.Manifest{}, nil, fmt.Errorf("%w: %w", plugin.ErrInvalid, err)
	}
	release, err := plugin.NewBuilder(manifest.Name, manifest.Version)
	if err == nil {
		err = release.AdmitLabel(plugin.Label{Description: manifest.Description})
	}
	if err != nil {
		return packagefile.Manifest{}, nil, fmt.Errorf("manifest: %w", err)
	}
	return manifest, release, nil
}

func parseMetadata(ctx context.Context, root packageFiles, hasQuery func(string) bool) (*plugin.Builder, error) {
	manifest, release, err := readManifest(ctx, root)
	if err != nil {
		return nil, err
	}
	for _, field := range manifest.UnknownFields {
		release.Report(plugin.Diagnostic{Component: plugin.Component{Kind: plugin.ComponentManifestField, Name: field}, Code: plugin.DiagnosticUnknownField})
	}
	if err := parseExtensions(manifest, release, ctx, root, hasQuery); err != nil {
		return nil, err
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	if err = parseSkills(ctx, root, release); err != nil {
		return nil, err
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	return release, nil
}

func admitManagedBackends(raw jsontext.Value, release *plugin.Builder, root packageFiles) error {
	var values []wireManagedBackend
	if err := framevalue.DecodeValue(raw, &values, "plugin declaration"); err != nil {
		return fmt.Errorf("%w: managed backend declarations: %w", plugin.ErrInvalid, err)
	}
	for _, value := range values {
		server := plugin.Server{Name: value.ID, Runtime: value.Runtime, Entry: value.Entry, ReceiptDatabase: value.ReceiptDatabase, Args: value.Args}
		if err := release.AdmitServer(server); err != nil {
			return fmt.Errorf("%w: managed backend %s: %w", plugin.ErrInvalid, value.ID, err)
		}
		file, err := root.openRegular(server.Entry, maxPackageBytes)
		if err != nil {
			return fmt.Errorf("%w: open backend %s: %w", plugin.ErrInvalid, value.ID, packageInputError(err))
		}
		if err := file.Close(); err != nil {
			return fmt.Errorf("pluginpackage: inspect backend %s: %w", value.ID, err)
		}
	}
	return nil
}

// Authoring reads a mutable source tree through the checked OS file opener.
// Distribution has already captured and verified every file in an imported tree.
type packageFiles struct {
	fs.FS
	openRegular func(string, int64) (fs.File, error)
}

func authoredFiles(root *os.Root) packageFiles {
	return packageFiles{FS: root.FS(), openRegular: func(name string, limit int64) (fs.File, error) {
		file, _, err := filesystem.OpenFileAt(root, name, limit)
		return file, err
	}}
}

func capturedFiles(files fs.FS) packageFiles {
	return packageFiles{FS: files, openRegular: func(name string, limit int64) (fs.File, error) {
		info, err := fs.Stat(files, name)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, filesystem.ErrNotRegular
		}
		if info.Size() > limit {
			return nil, filesystem.FileSizeLimitError{Size: info.Size(), Limit: limit}
		}
		return files.Open(name)
	}}
}
