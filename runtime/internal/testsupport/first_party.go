package testsupport

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

const nodeExecutable = "node"

func PrepareFirstPartyPackages(ctx context.Context, deployment localruntime.Distribution) error {
	if err := PrepareRuntimeCompanions(ctx, deployment); err != nil {
		return err
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return errors.New("locate first-party test sources")
	}
	script := filepath.Join(filepath.Dir(file), "../../..", "tooling", "plugins", "build-packages.mjs")
	command := exec.CommandContext(ctx, nodeExecutable, script, "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.PluginDirectory())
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
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return errors.New("locate node companion test preparation")
	}
	script := filepath.Join(filepath.Dir(file), "../../..", "tooling", "node-companion.mjs")
	command := exec.CommandContext(ctx, nodeExecutable, script, "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.Directory(), "--offline")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func CrashHelperEnvironment(t testing.TB, entries ...string) []string {
	t.Helper()
	// A crashed helper cannot clean up. testing.T.TempDir prefers GOTMPDIR
	// over the system temp directory, so the parent must own both.
	dir := disttest.TempDirectory(t)
	env := append(os.Environ(), entries...)
	return append(env, "TMPDIR="+dir, "GOTMPDIR="+dir)
}

func prepareNativeCompanions(ctx context.Context, directory string) error {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return errors.New("locate native companion sources")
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
