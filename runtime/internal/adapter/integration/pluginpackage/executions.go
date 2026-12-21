package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/frame/runtime/distribution"
	"github.com/Tangerg/frame/runtime/managed"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *Releases) Program(ctx context.Context, installation plugin.Installation, release plugin.Release, name mcpserver.ServerName) (program managed.Program, err error) {
	declared, found := release.Server(name)
	if !found || !installation.ServerEnabled(name) {
		return program, plugin.ErrUnavailable
	}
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
	process, err := r.process(installation, release, declared, directory, data)
	if err != nil {
		return program, err
	}
	if err := r.prepareData(installation.ID()); err != nil {
		return program, fmt.Errorf("%w: prepare server %q backend: %w", plugin.ErrUnavailable, name, err)
	}
	if err := r.realizeBackend(ctx, declared, data, release.Isolated()); err != nil {
		return program, fmt.Errorf("%w: server %q backend: %w", plugin.ErrUnavailable, name, err)
	}
	expected, err := r.expectedExecutable(declared, variant, manifest)
	if err != nil {
		return program, err
	}
	if release.Isolated() {
		program, err = r.isolatedProgram(process, directory, data)
		if err != nil {
			return program, err
		}
	} else {
		source, err := installation.ServerSource(release, name)
		if err != nil {
			return program, err
		}
		env, err := process.Environment(source, name)
		if err != nil {
			return program, err
		}
		program = managed.Program{Command: process.Command, ExecutableDigest: expected, Args: process.Args, Env: env, Directory: process.Dir}
	}
	program.ReleaseContent = lease.Close
	return program, nil
}

func (r *Releases) expectedExecutable(declared plugin.Server, variant distribution.Variant, manifest distribution.Manifest) (framevalue.Digest, error) {
	if declared.Runtime == plugin.Node {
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
	for _, artifact := range manifest.Artifacts {
		if artifact.Path == declared.Entry && artifact.Executable {
			return artifact.Digest, artifact.Digest.Validate()
		}
	}
	return framevalue.Digest{}, fmt.Errorf("%w: packaged executable %q is missing from the release", plugin.ErrInvalid, declared.Entry)
}

func selectedVariant(manifest distribution.Manifest, server mcpserver.ServerName) (distribution.Variant, error) {
	for _, unit := range manifest.Units {
		if unit.ID != plugins.BackendUnit(server) || unit.Profile != frame.LocalProcess {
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
