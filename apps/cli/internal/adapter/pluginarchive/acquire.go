package pluginarchive

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/spf13/fileflow"
)

func Acquire(ctx context.Context, source, destination string, expected framevalue.Digest) (_ string, err error) {
	if !filepath.IsAbs(destination) {
		return "", errors.New("plugin archive output must be an absolute local path")
	}
	destination = filepath.Clean(destination)
	staged, err := os.CreateTemp(filepath.Dir(destination), ".flame-plugin-*")
	if err != nil {
		return "", fmt.Errorf("stage plugin archive: %w", err)
	}
	defer func() {
		if cleanup := os.Remove(staged.Name()); cleanup != nil && !errors.Is(cleanup, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove plugin archive staging file: %w", cleanup))
		}
	}()
	err = (releasecatalog.Client{}).Download(ctx, source, expected, staged)
	if err == nil {
		err = staged.Sync()
	}
	if err := errors.Join(err, staged.Close()); err != nil {
		return "", fmt.Errorf("stage verified plugin archive: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	flow := fileflow.Flow{
		NoCreateDirs: true,
		FindAvailableName: func(path string) (string, error) {
			return "", &os.PathError{Op: "publish plugin archive", Path: path, Err: os.ErrExist}
		},
	}
	return flow.Rename(staged.Name(), destination)
}
