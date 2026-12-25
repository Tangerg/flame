//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package process

import (
	"os"
	"os/exec"
)

// A command cannot inherit the lease here, and none outlives its caller's job.
func HoldLease(*exec.Cmd, string) (*os.File, error) { return nil, nil }
