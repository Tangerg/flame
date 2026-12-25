//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package process

import (
	"errors"
	"os"
	"os/exec"

	"github.com/Tangerg/flame/sdk/go/filesystem"
	"golang.org/x/sys/unix"
)

// HoldLease gives the command a shared lease of the directory. It lasts until
// the command and its caller have both ended, so an exclusive lease waits for a
// command that outlived the process that started it.
func HoldLease(command *exec.Cmd, directory string) (*os.File, error) {
	file, _, err := filesystem.OpenDirectory(directory)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_SH|unix.LOCK_NB); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	command.ExtraFiles = append(command.ExtraFiles, file)
	return file, nil
}
