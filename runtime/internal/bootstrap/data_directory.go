package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

var errDataDirectoryInUse = errors.New("runtime data directory is already in use")

type dataDirectory struct {
	directory string
	lease     *filesystem.Lease
}

func openDataDirectory(ctx context.Context, directory string) (*dataDirectory, error) {
	if ctx == nil {
		return nil, errors.New("runtime ownership: context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if directory == "" {
		return nil, errors.New("runtime ownership: data directory is required")
	}
	if !filepath.IsAbs(directory) {
		return nil, errors.New("runtime ownership: data directory must be absolute")
	}
	cleaned := filepath.Clean(directory)
	if err := os.MkdirAll(cleaned, filesystem.PrivateDirectoryMode); err != nil {
		return nil, fmt.Errorf("runtime ownership: create data directory %q: %w", cleaned, err)
	}
	canonical, err := filesystem.CanonicalDirectory(cleaned)
	if err != nil {
		return nil, fmt.Errorf("runtime ownership: resolve data directory %q: %w", cleaned, err)
	}
	lease, err := filesystem.At(canonical).TryLease()
	if errors.Is(err, filesystem.ErrLeased) {
		return nil, fmt.Errorf("%w: %q", errDataDirectoryInUse, canonical)
	}
	if err != nil {
		return nil, fmt.Errorf("runtime ownership: acquire data directory %q: %w", canonical, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, lease.Release())
	}
	if err := os.Chmod(canonical, filesystem.PrivateDirectoryMode); err != nil {
		return nil, errors.Join(fmt.Errorf("runtime ownership: protect data directory %q: %w", canonical, err), lease.Release())
	}
	return &dataDirectory{directory: canonical, lease: lease}, nil
}

func (d *dataDirectory) validate() error {
	if err := d.lease.Verify(); err != nil {
		return fmt.Errorf("runtime ownership: data directory %q: %w", d.directory, err)
	}
	return nil
}

func (d *dataDirectory) Close() error {
	if err := d.lease.Release(); err != nil {
		return fmt.Errorf("runtime ownership: release data directory %q: %w", d.directory, err)
	}
	return nil
}
