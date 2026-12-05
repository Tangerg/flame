package testsupport

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

const nodeExecutable = "node"

func PrepareFirstPartyPackages(ctx context.Context, deployment localruntime.Distribution) error {
	if err := PrepareRuntimeCompanions(ctx, deployment); err != nil {
		return err
	}
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		return fmt.Errorf("locate first-party test sources")
	}
	script := filepath.Join(filepath.Dir(file), "../../..", "tooling", "plugins", "build-packages.mjs")
	command := exec.CommandContext(ctx, nodeExecutable, script, "--os", goruntime.GOOS, "--arch", goruntime.GOARCH, "--output", deployment.PluginDirectory())
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func PrepareRuntimeCompanions(ctx context.Context, deployment localruntime.Distribution) error {
	if err := prepareNativeCompanions(ctx, deployment.Directory()); err != nil {
		return err
	}
	return PrepareNode(ctx, deployment)
}

func PrepareNode(ctx context.Context, deployment localruntime.Distribution) error {
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		return fmt.Errorf("locate node companion test preparation")
	}
	script := filepath.Join(filepath.Dir(file), "../../..", "tooling", "node-companion.mjs")
	command := exec.CommandContext(ctx, nodeExecutable, script, "--os", goruntime.GOOS, "--arch", goruntime.GOARCH, "--output", deployment.Directory(), "--offline")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func CrashHelperEnvironment(t testing.TB, entries ...string) []string {
	t.Helper()
	// A helper killed at a crash cut never runs its own temporary-file cleanups.
	env := append(os.Environ(), "TMPDIR="+disttest.TempDirectory(t))
	return append(env, entries...)
}

func prepareNativeCompanions(ctx context.Context, directory string) error {
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		return fmt.Errorf("locate native companion sources")
	}
	command := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", directory,
		"github.com/Tangerg/frame/cmd/frame-runner", "./cmd/flame-worktree-writer", "./cmd/flame-plugin-sandbox")
	command.Dir = filepath.Join(filepath.Dir(file), "../..")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func CurrentDistribution(t testing.TB) localruntime.Distribution {
	t.Helper()
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		t.Fatal(err)
	}
	return deployment
}
