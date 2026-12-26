package filesystem

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

// TryLease gets the directory for its caller alone, or fails with [ErrLeased].
func (l Location) TryLease() (*Lease, error) {
	directory, err := l.OpenDirectory()
	if err != nil {
		return nil, err
	}
	volume, index, err := fileIdentity(directory.File)
	if err := errors.Join(err, directory.Close()); err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Global\Flame-Advisory-Directory-%08x-%016x`, volume, index))
	if err != nil {
		return nil, err
	}
	acquired, ended, released := make(chan error), make(chan struct{}), make(chan error)
	go func() {
		// A mutex belongs to the thread that acquired it.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		mutex, err := tryMutex(name)
		acquired <- err
		if err != nil {
			return
		}
		<-ended
		released <- errors.Join(windows.ReleaseMutex(mutex), windows.CloseHandle(mutex))
	}()
	if err := <-acquired; err != nil {
		return nil, err
	}
	return &Lease{location: l, directory: directory.info, release: sync.OnceValue(func() error {
		close(ended)
		return <-released
	})}, nil
}

func tryMutex(name *uint16) (windows.Handle, error) {
	mutex, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return 0, err
	}
	state, err := windows.WaitForSingleObject(mutex, 0)
	switch {
	case err != nil:
	case state == windows.WAIT_OBJECT_0, state == windows.WAIT_ABANDONED:
		return mutex, nil
	case state == uint32(windows.WAIT_TIMEOUT):
		err = ErrLeased
	default:
		err = fmt.Errorf("filesystem: unexpected state %d of a lease", state)
	}
	return 0, errors.Join(err, windows.CloseHandle(mutex))
}

// LeaseTo fails with [errors.ErrUnsupported], because no command can inherit a
// lease.
func (Location) LeaseTo(*exec.Cmd) (*Lease, error) { return nil, errors.ErrUnsupported }
