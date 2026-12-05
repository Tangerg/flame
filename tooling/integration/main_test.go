package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

func TestMain(tests *testing.M) { os.Exit(disttest.Run(tests, prepareDistribution)) }

func prepareDistribution(ctx context.Context, deployment localruntime.Distribution) error {
	_, source, _, _ := runtime.Caller(0)
	repository := filepath.Clean(filepath.Join(filepath.Dir(source), "../.."))
	buildCompanions := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-o", deployment.Directory(),
		"github.com/Tangerg/frame/cmd/frame-runner", "github.com/Tangerg/flame/runtime/cmd/flame-worktree-writer", "github.com/Tangerg/flame/runtime/cmd/flame-plugin-sandbox")
	buildCompanions.Dir = filepath.Join(repository, "tooling")
	buildCompanions.Env = append(os.Environ(), "GOWORK=off")
	buildCompanions.Stdout, buildCompanions.Stderr = os.Stdout, os.Stderr
	if err := buildCompanions.Run(); err != nil {
		return err
	}
	companion := exec.CommandContext(ctx, "node", filepath.Join(repository, "tooling/node-companion.mjs"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.Directory(), "--offline")
	companion.Stdout, companion.Stderr = os.Stdout, os.Stderr
	if err := companion.Run(); err != nil {
		return err
	}
	command := exec.CommandContext(ctx, "node", filepath.Join(repository, "tooling/plugins/build-packages.mjs"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.PluginDirectory())
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}
