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

func Main(name string, serve func(ctx context.Context, dataDirectory string) error) {
	// All backends of a Runtime write to one log.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)).With("backend", name))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, name, serve)
	stop()
	if err != nil {
		slog.Error("the backend stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, name string, serve func(context.Context, string) error) (err error) {
	data := os.Getenv(process.DataVariable)
	if !filepath.IsAbs(data) {
		return fmt.Errorf("%s: %s must be absolute", name, process.DataVariable)
	}
	lease, err := filesystem.AcquireDirectoryLease(ctx, data)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Release()) }()
	return serve(ctx, data)
}
