package runtimefixture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
)

func BuildRuntimeCompanions(ctx context.Context, deployment localruntime.Distribution) error {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return errors.New("locate first-party test sources")
	}
	repository := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../.."))
	if err := disttest.PrepareCompanions(ctx, deployment); err != nil {
		return err
	}
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", deployment.Directory(), "./cmd/flame-runtime")
	build.Dir = filepath.Join(repository, "runtime")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build test Runtime: %w", err)
	}
	return disttest.PreparePlugins(ctx, deployment, filepath.Join(filepath.Dir(file), "preset.json"))
}
