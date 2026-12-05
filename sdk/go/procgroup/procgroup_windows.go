//go:build windows

package procgroup

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// Prepare starts the command in its own process group so Stop can address the
// tree it spawns rather than the console's group.
func Prepare(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// Stop terminates the command and its descendants. taskkill /T walks the tree;
// when it is unavailable or races exit, the root process is killed directly.
func Stop(command *exec.Cmd) error {
	if command == nil || command.Process == nil {
		return os.ErrProcessDone
	}
	if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(command.Process.Pid)).Run(); err == nil {
		return nil
	}
	err := command.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return os.ErrProcessDone
	}
	return err
}
