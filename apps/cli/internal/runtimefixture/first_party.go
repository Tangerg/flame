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

const nodeExecutable = "node"

func BuildRuntimeCompanions(ctx context.Context, deployment localruntime.Distribution) error {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return fmt.Errorf("locate first-party test sources")
	}
	repository := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../.."))
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", deployment.Directory(),
		"github.com/Tangerg/frame/cmd/frame-runner", "./cmd/flame-worktree-writer",
		"./cmd/flame-runtime", "./cmd/flame-plugin-sandbox")
	build.Dir = filepath.Join(repository, "runtime")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build native Runtime companions: %w", err)
	}
	node := exec.CommandContext(ctx, nodeExecutable, filepath.Join(repository, "tooling/node-companion.mjs"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.Directory(), "--offline")
	node.Stdout, node.Stderr = os.Stdout, os.Stderr
	if err := node.Run(); err != nil {
		return fmt.Errorf("prepare pinned Node companion: %w", err)
	}
	script := filepath.Join(repository, "tooling", "plugins", "build-packages.mjs")
	command := exec.CommandContext(ctx, nodeExecutable, script, "--preset", filepath.Join(filepath.Dir(file), "preset.json"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.PluginDirectory())
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("build first-party test packages: %w", err)
	}
	return nil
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
