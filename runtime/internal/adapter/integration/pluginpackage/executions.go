package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	"github.com/Tangerg/frame/runtime/distribution"
	"github.com/Tangerg/frame/runtime/managed"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *Releases) Program(ctx context.Context, installation plugin.Installation, release plugin.Release) (program managed.Program, err error) {
	declared, serves := release.Backend()
	if !serves || !installation.Enabled() {
		return program, plugin.ErrUnavailable
	}
	lease, err := r.acquire(ctx, release.Digest())
	if err != nil {
		return program, err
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
	variant, err := selectedVariant(manifest)
	if err != nil {
		return program, err
	}
	data := r.dataRoot(installation.ID())
	command, args, err := r.command(declared, directory, data)
	if err != nil {
		return program, err
	}
	if err := r.prepareData(installation.ID()); err != nil {
		return program, fmt.Errorf("%w: %w", plugin.ErrUnavailable, err)
	}
	expected, err := r.expectedExecutable(declared, variant, manifest)
	if err != nil {
		return program, err
	}
	if release.Isolated() {
		program, err = r.isolatedProgram(command, args, release, directory, data)
	} else {
		program = managed.Program{Command: command, ExecutableDigest: expected, Args: args, Directory: directory}
		program.Env, err = r.environmentOf(installation, release, directory, data)
	}
	if err != nil {
		return program, err
	}
	program.ReleaseContent = lease.Close
	return program, nil
}

func (r *Releases) expectedExecutable(declared plugin.Backend, variant distribution.Variant, manifest distribution.Manifest) (framevalue.Digest, error) {
	if declared.Runtime == plugin.Node {
		node, err := r.node()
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

func selectedVariant(manifest distribution.Manifest) (distribution.Variant, error) {
	unit, _ := manifest.Unit(backend.UnitID)
	for _, variant := range unit.Variants {
		if variant.OS == runtime.GOOS && variant.Arch == runtime.GOARCH {
			return variant, nil
		}
	}
	return distribution.Variant{}, fmt.Errorf("%w: package has no process entry for %s/%s", plugin.ErrUnavailable, runtime.GOOS, runtime.GOARCH)
}
