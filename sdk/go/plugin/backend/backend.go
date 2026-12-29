// Package backend serves the backend of a plugin, which Runtime starts as a
// process of its own and speaks to over standard input and output.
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

// Main runs serve as the backend of a plugin until it returns or the process is
// told to stop. Meanwhile no other process holds the data directory. If serve
// fails, Main logs the error and exits with status 1.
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
	lease, err := filesystem.At(data).Lease(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Release()) }()
	return serve(ctx, data)
}
