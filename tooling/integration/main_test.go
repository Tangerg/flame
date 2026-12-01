package integration

import (
	"context"
	"io/fs"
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
	buildCompanions := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-mod=readonly", "-trimpath", "-o", deployment.Directory(),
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
	command := exec.CommandContext(ctx, "node", filepath.Join(repository, "plugins/scripts/build-packages.mjs"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", deployment.PluginDirectory())
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

func tempRuntimeDirectory(t *testing.T) string {
	t.Helper()
	// The runner's Unix endpoint has a platform pathname limit independent
	// of the full integration test and subtest names.
	directory, err := os.MkdirTemp("", "flame-integration-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return os.Chmod(path, 0700)
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
		if err := os.RemoveAll(directory); err != nil {
			t.Error(err)
		}
	})
	return directory
}
