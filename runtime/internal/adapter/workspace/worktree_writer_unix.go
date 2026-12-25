//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package workspace

import (
	"os"
	"os/exec"
	"syscall"

	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"golang.org/x/sys/unix"
)

const taskWriterDirectoryDescriptor = 3

func retainTaskWriterDirectory(command *exec.Cmd, directory string) (*os.File, error) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return process.HoldLease(command, directory)
}

func inheritedTaskWriterDirectory() *os.File {
	unix.CloseOnExec(taskWriterDirectoryDescriptor)
	return os.NewFile(taskWriterDirectoryDescriptor, taskWriteDirectory)
}
