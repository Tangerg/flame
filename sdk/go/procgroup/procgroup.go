// Package procgroup stops the helpers a command starts, including those
// still running after the command itself has exited.
package procgroup

import (
	"errors"
	"os"
	"os/exec"
	"sync"
)

// Run owns the process group through cancellation and normal exit.
func Run(command *exec.Cmd) error {
	stop := Prepare(command)
	return errors.Join(command.Run(), stop())
}

// Prepare binds a process group before Start. Call the returned function
// after Wait, even on success. It can also stop the group while Wait runs.
func Prepare(command *exec.Cmd) func() error {
	configure(command)
	// A late second signal could hit a reused group ID. Pass ErrProcessDone
	// through to os/exec so an already finished command keeps its exit status.
	cancel := sync.OnceValue(func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		return terminate(command.Process)
	})
	if command.Cancel != nil {
		command.Cancel = cancel
	}
	return func() error {
		err := cancel()
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		return err
	}
}
