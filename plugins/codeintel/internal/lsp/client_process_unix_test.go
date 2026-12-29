//go:build unix

package lsp

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLanguageServerCanFlushItsLastNotification(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls is not installed")
	}
	// A launcher can still have buffered notifications when its server exits.
	const launch = `set -e
gopls
last='{"jsonrpc":"2.0","method":"window/logMessage","params":{"type":4,"message":"done"}}'
printf 'Content-Length: %d\r\n\r\n%s' "${#last}" "$last"`
	servers := mustNewServers(t, []ServerSpec{{
		Name: "gopls", Command: "/bin/sh", Args: []string{"-c", launch},
		Languages: map[string]string{".go": "go"}, RootMarkers: []string{"go.mod"},
	}})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if _, err := servers.DocumentSymbols(ctx, writeModule(t), "main.go"); err != nil {
		t.Fatal(err)
	}
}

func TestFailedInitializationReclaimsServerDescendants(t *testing.T) {
	for _, test := range []struct {
		name string
		end  string
	}{
		{name: "launcher_exits", end: "exit 0"},
		{name: "initialization_canceled", end: "wait"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			pidFile := filepath.Join(root, "descendant.pid")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			servers, err := NewServers(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = servers.Close() })
			result := make(chan error, 1)
			go func() {
				_, err := servers.clientFor(t.Context(), root, ServerSpec{
					Name: "process-test", Command: "/bin/sh",
					Args: []string{"-c", `sleep 30 & echo $! > "$0"; ` + test.end, pidFile},
				})
				result <- err
			}()

			pid := awaitDescendantPID(t, pidFile)
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			cancel()
			select {
			case err := <-result:
				if err == nil {
					t.Fatal("server without an initialize response was admitted")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("failed initialization did not join server cleanup")
			}
			for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
				if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatalf("language server descendant %d survived initialization cleanup", pid)
		})
	}
}

func awaitDescendantPID(t *testing.T, path string) int {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		data, err := os.ReadFile(path)
		if err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("server did not publish its descendant PID")
	return 0
}
