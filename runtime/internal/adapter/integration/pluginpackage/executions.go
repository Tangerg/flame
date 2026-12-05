package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/frame/sdk/go/distribution"
	"github.com/Tangerg/frame/sdk/go/managed"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *Releases) Program(ctx context.Context, installation plugin.Installation, release plugin.Release, name mcpserver.ServerName) (program managed.Program, err error) {
	declaration := release.Declaration()
	index := slices.IndexFunc(declaration.Servers, func(server plugin.Server) bool { return server.Name == name })
	if index < 0 || !installation.ServerEnabled(name) {
		return program, plugin.ErrUnavailable
	}
	declared := declaration.Servers[index]
	lease, err := r.content.Acquire(ctx, release.Digest())
	if err != nil {
		return program, errors.Join(plugin.ErrUnavailable, err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, lease.Close())
		}
	}()
	directory, err := lease.Directory()
	if err != nil {
		return program, err
	}
	manifest := lease.Snapshot().Manifest
	variant, err := selectedVariant(manifest, name)
	if err != nil {
		return program, err
	}
	data := r.dataRoot(installation.ID())
	server, err := r.descriptorServer(installation, release, declaration, declared, directory, data)
	if err != nil {
		return program, err
	}
	process, ok := server.Connection.(mcpserver.StdioConnection)
	if !ok {
		return program, fmt.Errorf("%w: server %q requires a process", plugin.ErrInvalid, name)
	}
	if err := r.prepareBackend(installation.ID(), declared); err != nil {
		return program, fmt.Errorf("%w: prepare server %q backend: %w", plugin.ErrUnavailable, name, err)
	}
	if err := r.realizeBackend(ctx, server, declared, directory, data, declaration.Isolated); err != nil {
		return program, fmt.Errorf("%w: server %q backend: %w", plugin.ErrUnavailable, name, err)
	}
	expected, err := r.expectedExecutable(declared, variant, manifest)
	if err != nil {
		return program, err
	}
	if declaration.Isolated {
		program, err = r.isolatedProgram(process, directory, data)
		if err != nil {
			return program, err
		}
	} else {
		program = managed.Program{Command: process.Command, ExecutableDigest: expected, Args: process.Args, Env: process.Environment(), Directory: process.Dir}
	}
	program.ReleaseContent = lease.Close
	return program, nil
}

func (r *Releases) expectedExecutable(declared plugin.Server, variant distribution.Variant, manifest distribution.Manifest) (framevalue.Digest, error) {
	if _, managed := declared.Startup.(plugin.ManagedBackend); managed {
		node, err := r.deployment.Node()
		if err != nil {
			return framevalue.Digest{}, err
		}
		expected, err := framevalue.ParseDigest(node.ExecutableDigest())
		if err != nil {
			return framevalue.Digest{}, err
		}
		if variant.Runtime == nil || expected != variant.Runtime.Digest {
			return framevalue.Digest{}, fmt.Errorf("%w: installed interpreter differs from its original runtime pin", plugin.ErrUnavailable)
		}
		return expected, nil
	}
	command, packaged := declared.PackagedCommand()
	if !packaged {
		return framevalue.Digest{}, fmt.Errorf("%w: installed process entry must be a packaged executable", plugin.ErrInvalid)
	}
	for _, artifact := range manifest.Artifacts {
		if artifact.Path == command && artifact.Executable {
			return artifact.Digest, artifact.Digest.Validate()
		}
	}
	return framevalue.Digest{}, fmt.Errorf("%w: packaged executable %q is missing from the release", plugin.ErrInvalid, command)
}

func selectedVariant(manifest distribution.Manifest, server mcpserver.ServerName) (distribution.Variant, error) {
	for _, unit := range manifest.Units {
		if unit.ID != plugins.BackendUnit(server) || unit.Profile != pluginmcp.ProcessProfile {
			continue
		}
		for _, variant := range unit.Variants {
			if variant.OS == runtime.GOOS && variant.Arch == runtime.GOARCH {
				return variant, nil
			}
		}
	}
	return distribution.Variant{}, fmt.Errorf("%w: package has no process entry for %s/%s", plugin.ErrUnavailable, runtime.GOOS, runtime.GOARCH)
}
