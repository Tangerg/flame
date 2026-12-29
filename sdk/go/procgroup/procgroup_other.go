//go:build !unix && !windows

package procgroup

import (
	"os"
	"os/exec"
)

func configure(*exec.Cmd) {}

func terminate(process *os.Process) error {
	return process.Kill()
}
