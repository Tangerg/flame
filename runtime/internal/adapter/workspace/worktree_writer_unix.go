//go:build unix

package workspace

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

const taskWriterDirectoryDescriptor = 3

func detachTaskWriter(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func inheritedTaskWriterDirectory() *os.File {
	unix.CloseOnExec(taskWriterDirectoryDescriptor)
	return os.NewFile(taskWriterDirectoryDescriptor, taskWriteDirectory)
}
