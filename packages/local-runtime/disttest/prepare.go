package disttest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

// PrepareRuntime installs the shipped preset beside a test executable.
func PrepareRuntime(ctx context.Context, deployment localruntime.Distribution) error {
	if err := PrepareCompanions(ctx, deployment); err != nil {
		return err
	}
	return PreparePlugins(ctx, deployment, "")
}

func PrepareCompanions(ctx context.Context, deployment localruntime.Distribution) error {
	return stage(ctx, "runtime-companions.mjs", deployment.Directory())
}

func PrepareNode(ctx context.Context, deployment localruntime.Distribution) error {
	return stage(ctx, "node-companion.mjs", deployment.Directory(), "--offline")
}

func PreparePlugins(ctx context.Context, deployment localruntime.Distribution, preset string) error {
	var args []string
	if preset != "" {
		args = []string{"--preset", preset}
	}
	return stage(ctx, "plugins/build-packages.mjs", deployment.PluginDirectory(), args...)
}

func stage(ctx context.Context, script, output string, options ...string) error {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return errors.New("disttest: locate distribution sources")
	}
	path := filepath.Join(filepath.Dir(file), "../../../tooling", script)
	args := []string{path, "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", output}
	command := exec.CommandContext(ctx, "node", append(args, options...)...)
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("disttest: %s: %w", script, err)
	}
	return nil
}
