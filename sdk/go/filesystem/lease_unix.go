//go:build unix

package filesystem

import (
	"errors"
	"os/exec"
	"sync"

	"golang.org/x/sys/unix"
)

// TryLease gets the directory for its caller alone, or fails with [ErrLeased].
func (l Location) TryLease() (*Lease, error) {
	directory, err := l.lock(unix.LOCK_EX)
	if err != nil {
		return nil, err
	}
	return &Lease{location: l, directory: directory.info, release: sync.OnceValue(func() error {
		// A program that is being started can have a copy of the descriptor.
		return errors.Join(unix.Flock(int(directory.Fd()), unix.LOCK_UN), directory.Close())
	})}, nil
}

// LeaseTo gets the directory for the command, together with others that got it
// this way. The lease lasts until the command and its caller have both ended, so
// that [Location.Lease] waits for a command that outlived its caller. Where no
// command can inherit a lease it fails with [errors.ErrUnsupported].
func (l Location) LeaseTo(command *exec.Cmd) (*Lease, error) {
	directory, err := l.lock(unix.LOCK_SH)
	if err != nil {
		return nil, err
	}
	command.ExtraFiles = append(command.ExtraFiles, directory.File)
	return &Lease{location: l, directory: directory.info, release: sync.OnceValue(directory.Close)}, nil
}

func (l Location) lock(how int) (*File, error) {
	directory, err := l.OpenDirectory()
	if err != nil {
		return nil, err
	}
	err = unix.Flock(int(directory.Fd()), how|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		err = ErrLeased
	}
	if err != nil {
		return nil, errors.Join(err, directory.Close())
	}
	return directory, nil
}
