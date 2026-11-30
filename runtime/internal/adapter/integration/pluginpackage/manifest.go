package pluginpackage

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/frame"
	framevalue "github.com/Tangerg/frame/value"
)

const jsonNull = "null"

const MCPSchema = "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json"

func parse(ctx context.Context, root *os.Root, digest framevalue.Digest, hasQuery func(string) bool) (plugin.Release, error) {
	builder, err := parseMetadata(ctx, root, hasQuery)
	if err != nil {
		return plugin.Release{}, err
	}
	return builder.Release(digest)
}

func parseMetadata(ctx context.Context, root *os.Root, hasQuery func(string) bool) (*plugin.Builder, error) {
	body, err := read(ctx, root, packagefile.ManifestName, maxManifestBytes)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errResourceLimit) {
			return nil, fmt.Errorf("%w: manifest: %w", plugin.ErrInvalid, err)
		}
		return nil, fmt.Errorf("pluginpackage: read manifest: %w", err)
	}
	manifest, err := packagefile.ParseManifest(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", plugin.ErrInvalid, err)
	}
	release, err := plugin.NewBuilder(manifest.Name, manifest.Version, manifest.Description)
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	for _, field := range manifest.UnknownFields {
		release.Report(plugin.Diagnostic{Component: plugin.Component{Kind: plugin.ComponentManifestField, Name: field}, Code: plugin.DiagnosticUnknownField})
	}
	nativeServers, err := parseMCP(ctx, root, release)
	if err != nil {
		return nil, err
	}
	if len(manifest.Extensions) != 0 {
		if err := parseExtensions(manifest.Extensions, release, ctx, root, nativeServers, hasQuery); err != nil {
			return nil, err
		}
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
	}
	if err = parseSkills(ctx, root, release); err != nil {
		return nil, err
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	return release, nil
}

func admitManagedBackends(raw jsontext.Value, release *plugin.Builder, root *os.Root, nativeServers []string) error {
	var values []wireManagedBackend
	if err := framevalue.DecodeValue(raw, &values, "plugin declaration"); err != nil {
		return fmt.Errorf("%w: managed backend declarations: %w", plugin.ErrInvalid, err)
	}
	for _, value := range values {
		if slices.Contains(nativeServers, value.ID.String()) {
			return fmt.Errorf("%w: server %s has native and managed startup declarations", plugin.ErrInvalid, value.ID)
		}
		server := plugin.Server{Name: value.ID, Startup: plugin.ManagedBackend{Runtime: value.Runtime, Entry: value.Entry}}
		if err := inspectServerFiles(root, server); err != nil {
			return fmt.Errorf("%w: managed backend %s: %w", plugin.ErrInvalid, value.ID, err)
		}
		if err := release.AdmitServer(server); err != nil {
			return fmt.Errorf("%w: managed backend %s: %w", plugin.ErrInvalid, value.ID, err)
		}
	}
	return nil
}
