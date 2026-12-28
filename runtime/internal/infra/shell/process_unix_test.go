//go:build unix

package shell

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

const shellDescendantPIDEnv = "SCOPE_EXEC_DESCENDANT_PID_FILE"

func TestShellKillReclaimsDescendants(t *testing.T) {
	pidFile := t.TempDir() + "/descendant.pid"
	t.Setenv(shellDescendantPIDEnv, pidFile)
	shells := unconfinedShells(t)
	t.Cleanup(func() { _ = shells.Close() })

	sh, err := shells.Launch(
		t.Context(),
		session.ShellOrigin{SessionID: ""},
		shellWorkspace(t),
		`sleep 30 &
echo $! > "$SCOPE_EXEC_DESCENDANT_PID_FILE.tmp"
mv "$SCOPE_EXEC_DESCENDANT_PID_FILE.tmp" "$SCOPE_EXEC_DESCENDANT_PID_FILE"
wait`,
		0,
		false,
	)
	if err != nil {
		t.Fatalf("launch shell: %v", err)
	}
	output, err := shells.Retain(sh)
	if err != nil {
		t.Fatal(err)
	}
	pid := waitForShellDescendantPID(t, pidFile)
	t.Cleanup(func() {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			t.Errorf("clean leaked descendant %d: %v", pid, err)
		}
	})

	if _, requested, err := shells.Stop("", output.Shell.ID); err != nil || !requested {
		t.Fatalf("Stop = (requested=%v, err=%v), want stopped running shell", requested, err)
	}
	waitDone(t, sh)
	if waitForShellProcessExit(pid, 2*time.Second) {
		return
	}
	t.Fatalf("shell descendant %d survived Kill", pid)
}

func waitForShellDescendantPID(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil {
			pid, parseErr := strconv.Atoi(strings.TrimSpace(string(data)))
			if parseErr != nil {
				t.Fatalf("parse descendant PID: %v", parseErr)
			}
			return pid
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("read descendant PID: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("shell did not publish its descendant PID")
	return 0
}

func waitForShellProcessExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}
