package backend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
)

func Main(serve func(ctx context.Context, dataDirectory string) error) {
	data := os.Getenv(process.DataVariable)
	// The backends of all plugins write to one log.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)).With("plugin", os.Getenv(process.NameVariable)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, data, serve)
	stop()
	if err != nil {
		slog.Error("the backend stopped", "data", data, "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, data string, serve func(context.Context, string) error) (err error) {
	if !filepath.IsAbs(data) {
		return fmt.Errorf("backend: %s must be absolute", process.DataVariable)
	}
	lease, err := filesystem.AcquireDirectoryLease(ctx, data)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Release()) }()
	return serve(ctx, data)
}
