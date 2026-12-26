package pluginpackage

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"

	"github.com/Tangerg/frame/runtime/distribution"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	nativeOperatingSystems = []string{"darwin", "linux", "windows"}
	nativeArchitectures    = []string{"amd64", "arm64"}
)

func supportsNative(target plugin.Target) bool {
	return slices.Contains(nativeOperatingSystems, target.OS) && slices.Contains(nativeArchitectures, target.Arch)
}

// BuildRelease gives the package in source the manifest that makes it a release.
// The author learns of everything that Runtime would leave out of it.
func BuildRelease(ctx context.Context, source string, target plugin.Target, archive io.Writer, hasQuery func(string) bool) (_ plugin.Release, err error) {
	if !filepath.IsAbs(source) || archive == nil {
		return plugin.Release{}, plugin.ErrInvalid
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return plugin.Release{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	contents, err := readContents(ctx, authoredFiles(root), hasQuery)
	if err != nil {
		return plugin.Release{}, err
	}
	if err := contents.complete(); err != nil {
		return plugin.Release{}, plugin.Refuse(err)
	}
	manifest, err := authorManifest(contents.declaration, contents.modules, target)
	if err != nil {
		return plugin.Release{}, err
	}
	manifest.Artifacts, err = inventoryArtifacts(ctx, root, manifest)
	if err != nil {
		return plugin.Release{}, err
	}
	built, err := distribution.Build(ctx, source, manifest, archive)
	if err != nil {
		return plugin.Release{}, err
	}
	release, err := contents.release(built)
	if err != nil {
		return plugin.Release{}, err
	}
	return release, writeRecord(root, distribution.ManifestName, built.Manifest)
}

func (c contents) complete() error {
	var omitted []error
	for _, field := range c.omissions.Fields {
		omitted = append(omitted, fmt.Errorf("%s has the unknown field %q", packagefile.ManifestName, field))
	}
	for _, skill := range c.omissions.Skills {
		omitted = append(omitted, fmt.Errorf("Skill %q: %s", skill.Name, skill.Reason))
	}
	return errors.Join(omitted...)
}

// A native variant entry must already be executable because the archive preserves
// the author's mode.
func inventoryArtifacts(ctx context.Context, root *os.Root, manifest distribution.Manifest) ([]distribution.Artifact, error) {
	nativeEntries := make(map[string]struct{})
	for _, unit := range manifest.Units {
		for _, variant := range unit.Variants {
			if variant.Runtime == nil {
				nativeEntries[variant.Path] = struct{}{}
			}
		}
	}
	var artifacts []distribution.Artifact
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." || entry.IsDir() || name == distribution.ManifestName {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return plugin.Refuse(fmt.Errorf("%q is not a regular file", name))
		}
		executable := info.Mode().Perm()&filesystem.ExecutableBits != 0
		if _, native := nativeEntries[name]; native {
			if !executable && runtime.GOOS != "windows" {
				return plugin.Refuse(fmt.Errorf("backend: %q is not executable", name))
			}
			executable = true
		}
		artifacts = append(artifacts, distribution.Artifact{Path: name, Executable: executable})
		return nil
	})
	return artifacts, err
}

func writeRecord(root *os.Root, name string, record any) error {
	encoded, err := json.Marshal(record, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	return root.WriteFile(name, append(encoded, '\n'), filesystem.PrivateFileMode)
}

func authorManifest(declaration plugin.Declaration, modules map[plugin.ContributionID]plugin.ComponentModule, target plugin.Target) (distribution.Manifest, error) {
	manifest := distribution.Manifest{Package: declaration.Name, Version: declaration.Version, Artifacts: []distribution.Artifact{}, Units: []distribution.Unit{}}
	projection, err := plugins.ProjectFrameworkDeclaration(declaration, nil)
	if err != nil {
		return manifest, err
	}
	components := make(map[frame.UnitID]plugin.ContributionID, len(modules))
	for id := range modules {
		components[plugins.ComponentUnit(id)] = id
	}
	referenced := make(map[frame.ContractRef]bool)
	metadata := make(map[string]framevalue.JSON, len(declaration.PointValues))
	for _, point := range declaration.PointValues {
		metadata[point.ID.String()] = point.Value
	}
	for _, projected := range projection.Units {
		declared := projected.Declaration
		unit := distribution.Unit{ID: declared.ID, Profile: declared.Profile}
		for _, imported := range declared.Imports {
			unit.Imports = append(unit.Imports, imported.ImportRequirement)
			referenced[imported.Contract] = true
		}
		for _, exported := range declared.Exports {
			value := distribution.Export{ExportDeclaration: exported}
			if unit.ID == plugins.PointValuesUnit {
				value.Metadata = metadata[exported.Name]
			}
			unit.Exports = append(unit.Exports, value)
			referenced[exported.Contract] = true
		}
		switch unit.Profile {
		case frame.LocalProcess:
			variants, err := processVariants(*declaration.Backend, target)
			if err != nil {
				return manifest, err
			}
			unit.Variants = variants
		case frame.BrowserJS:
			id := components[unit.ID]
			module, err := frameModule(modules[id])
			if err != nil {
				return manifest, plugin.Refuse(fmt.Errorf("component %q: %w", id, err))
			}
			unit.Module = module
		case frame.NativeGo:
		default:
			return manifest, fmt.Errorf("pluginpackage: unsupported Flame profile %s", unit.Profile)
		}
		manifest.Units = append(manifest.Units, unit)
	}
	for _, contract := range projection.Contracts {
		if ref := contract.Ref(); !referenced[ref] {
			manifest.AdditionalContracts = append(manifest.AdditionalContracts, ref)
		}
	}
	return manifest, nil
}

func processVariants(backend plugin.Backend, target plugin.Target) ([]distribution.Variant, error) {
	if backend.Runtime == plugin.Native {
		if !supportsNative(target) {
			return nil, plugin.Refuse(fmt.Errorf("a native backend needs an operating system (%s) and an architecture (%s), not %q and %q",
				strings.Join(nativeOperatingSystems, ", "), strings.Join(nativeArchitectures, ", "), target.OS, target.Arch))
		}
		return []distribution.Variant{{OS: target.OS, Arch: target.Arch, Path: backend.Entry}}, nil
	}
	targets, err := localruntime.NodeTargets()
	if err != nil {
		return nil, err
	}
	variants := make([]distribution.Variant, 0, len(targets))
	for _, selected := range targets {
		executable, err := framevalue.ParseDigest(selected.ExecutableDigest)
		if err != nil {
			return nil, fmt.Errorf("node %s/%s executable: %w", selected.OS, selected.Arch, err)
		}
		variants = append(variants, distribution.Variant{
			OS: selected.OS, Arch: selected.Arch, Path: backend.Entry,
			Runtime: &distribution.RuntimeReference{Name: string(backend.Runtime), Version: selected.Version, Digest: executable},
		})
	}
	return variants, nil
}

// validateProjection proves that a manifest is the one that BuildRelease makes
// from the declaration.
func validateProjection(release plugin.Release, manifest distribution.Manifest) error {
	target, _ := release.NativeHost()
	expected, err := authorManifest(release.Declaration(), release.Inventory().Modules, target)
	if err != nil {
		return err
	}
	expected.Artifacts = manifest.Artifacts
	identity, err := expected.Identity()
	if err != nil {
		return err
	}
	actual, err := manifest.Identity()
	if err != nil {
		return err
	}
	if identity != actual {
		return plugin.Refuse(fmt.Errorf("%s is not what Flame's package tool writes for this package", distribution.ManifestName))
	}
	return nil
}
