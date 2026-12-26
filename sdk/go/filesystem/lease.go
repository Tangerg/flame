package filesystem

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/Tangerg/frame/sdk/go"
)

// ErrLeased refuses a directory that somebody else uses.
var ErrLeased = errors.New("filesystem: the directory is in use")

const leaseRetryInterval = time.Millisecond

// Lease is the right to use a directory. It counts among the programs that ask
// for one and ends with the program that has it.
type Lease struct {
	location  Location
	directory os.FileInfo
	release   func() error
}

// Lease waits until [Location.TryLease] gets the directory.
func (l Location) Lease(ctx context.Context) (*Lease, error) {
	retry := time.NewTicker(leaseRetryInterval)
	defer retry.Stop()
	for {
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		lease, err := l.TryLease()
		if !errors.Is(err, ErrLeased) {
			return lease, err
		}
		select {
		case <-ctx.Done():
		case <-retry.C:
		}
	}
}

// Verify fails with [ErrChanged] once the directory is not at its location any
// more.
func (l *Lease) Verify() error {
	current, err := l.location.Stat()
	if err != nil {
		return lost(err)
	}
	if !os.SameFile(l.directory, current) {
		return ErrChanged
	}
	return nil
}

func (l *Lease) Release() error { return l.release() }
