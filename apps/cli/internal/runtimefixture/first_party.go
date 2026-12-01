package runtimefixture

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

const (
	firstPartyDirectoryVariable = "FLAME_TEST_FIRST_PARTY_DIRECTORY"
	nodeExecutable              = "node"
)

func BuildRuntimeCompanions(ctx context.Context, deployment localruntime.Distribution) error {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return fmt.Errorf("locate first-party test sources")
	}
	repository := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../.."))
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", deployment.Directory(),
		"github.com/Tangerg/frame/cmd/frame-runner", "github.com/Tangerg/flame/runtime/cmd/flame-worktree-writer",
		"github.com/Tangerg/flame/runtime/cmd/flame-runtime", "github.com/Tangerg/flame/runtime/cmd/flame-plugin-sandbox")
	build.Dir = filepath.Join(repository, "apps", "cli")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build native Runtime companions: %w", err)
	}
	node := exec.CommandContext(ctx, nodeExecutable, filepath.Join(repository, "tooling/node-companion.mjs"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.Directory(), "--offline")
	node.Stdout, node.Stderr = os.Stdout, os.Stderr
	if err := node.Run(); err != nil {
		return fmt.Errorf("prepare pinned Node companion: %w", err)
	}
	script := filepath.Join(repository, "plugins", "scripts", "build-packages.mjs")
	command := exec.CommandContext(ctx, nodeExecutable, script, "--preset", filepath.Join(filepath.Dir(file), "preset.json"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.PluginDirectory())
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("build first-party test packages: %w", err)
	}
	return nil
}

func RunWithRuntimeCompanions(tests *testing.M) int {
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	directory := deployment.PluginDirectory()
	if os.Getenv(firstPartyDirectoryVariable) == directory {
		return tests.Run()
	}
	status := 1
	if err := BuildRuntimeCompanions(context.Background(), deployment); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else if err := os.Setenv(firstPartyDirectoryVariable, directory); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		status = tests.Run()
	}
	if err := os.RemoveAll(directory); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := os.RemoveAll(filepath.Join(deployment.Directory(), "runtimes")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	for _, path := range []string{deployment.RunnerExecutable(), filepath.Join(deployment.Directory(), "flame-worktree-writer"), filepath.Join(deployment.Directory(), "flame-runtime"), filepath.Join(deployment.Directory(), "flame-plugin-sandbox")} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return status
}

func TempDirectory(t testing.TB) string {
	t.Helper()
	// Unix socket paths have an OS length bound, so the fixture owns a short root
	// instead of deriving it from a long test name.
	directory, err := os.MkdirTemp("", "flame-cli-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer func() {
			if err := os.RemoveAll(directory); err != nil {
				t.Error(err)
			}
		}()
		if err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return os.Chmod(path, filesystem.PrivateDirectoryMode)
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
	})
	return directory
}
