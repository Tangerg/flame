//go:build unix

package procgroup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// A command that starts a session of its own already leads its process group.
func configure(command *exec.Cmd) {
	if command.SysProcAttr == nil || !command.SysProcAttr.Setsid {
		command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
}

func terminate(process *os.Process) error {
	err := stopGroup(process.Pid)
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("procgroup: stop group %d: %w", process.Pid, err)
	}
	return err
}
