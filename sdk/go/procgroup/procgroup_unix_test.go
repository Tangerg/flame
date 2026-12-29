//go:build unix

package procgroup

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestRunStopsHelpersAfterTheLaunchingShellExits(t *testing.T) {
	command := exec.CommandContext(t.Context(), "/bin/sh", "-c",
		"sleep 30 </dev/null >/dev/null 2>&1 & echo $!")
	var output bytes.Buffer
	command.Stdout = &output
	if err := Run(command); err != nil {
		t.Fatalf("the launching shell did not exit cleanly: %v", err)
	}
	var pid int
	if _, err := fmt.Fscan(&output, &pid); err != nil || pid <= 0 {
		t.Fatalf("the shell did not report the helper pid: %d, %v", pid, err)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("process %d outlived its group", pid)
}
