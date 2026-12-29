//go:build unix

package procgroup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func configure(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func terminate(process *os.Process) error {
	err := stopGroup(process.Pid)
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("procgroup: stop group %d: %w", process.Pid, err)
	}
	return err
}
