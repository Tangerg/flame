//go:build !unix

package workspace

import (
	"os"
	"os/exec"
)

func detachTaskWriter(*exec.Cmd) {}

func inheritedTaskWriterDirectory() *os.File { return nil }
