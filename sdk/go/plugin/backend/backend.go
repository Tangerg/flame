package backend

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
)

func Main(name string, serve func(ctx context.Context, dataDirectory string) error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, name, serve)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// MainWithReceipts opens the installation lease before handing the backend
// its declared database. Only the backend creates or writes the database.
func MainWithReceipts(name string, serve func(context.Context, string) error) {
	Main(name, func(ctx context.Context, data string) error {
		path := os.Getenv(process.ReceiptDatabaseVariable)
		if filepath.Dir(path) != data || !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return fmt.Errorf("%s: a receipt database inside the installation is required", name)
		}
		return serve(ctx, path)
	})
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
