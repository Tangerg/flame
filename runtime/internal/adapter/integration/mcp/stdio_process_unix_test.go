//go:build unix

package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const (
	stdioProcessRoleEnv = "SCOPE_MCP_STDIO_PROCESS_ROLE"
	stdioDescendantPID  = "SCOPE_MCP_STDIO_DESCENDANT_PID"
)

func TestMain(m *testing.M) {
	switch os.Getenv(stdioProcessRoleEnv) {
	case "server":
		runStdioProcessServer()
		os.Exit(0)
	case "descendant":
		runStdioProcessDescendant()
		os.Exit(0)
	case "nonzero-exit":
		server := sdk.NewServer(&sdk.Implementation{Name: "nonzero-exit-server", Version: "v1"}, nil)
		_ = server.Run(context.Background(), &sdk.StdioTransport{})
		os.Exit(3)
	default:
		os.Exit(m.Run())
	}
}

func TestStdioSessionCleanupKillsDescendants(t *testing.T) {
	pidFile := t.TempDir() + "/descendant.pid"
	client := sdk.NewClient(&sdk.Implementation{Name: "process-owner-test", Version: "v1"}, nil)
	timeout := 2 * time.Second
	config := ServerConfig{
		Server: mcpserver.Server{
			Source:           mcpserver.UserSource(),
			Name:             testsupport.ServerName("process-owner-test"),
			HandshakeTimeout: mustHandshakeTimeout(t, timeout),
			Connection: mcpserver.StdioConnection{Command: os.Args[0], Env: stdioProcessEnvironment(map[string]string{
				stdioProcessRoleEnv: "server",
				stdioDescendantPID:  pidFile,
			})},
		},
	}
	session, cleanup, err := dial(t.Context(), t.Context(), client, &launch{config: config}, config.HandshakeTimeout)
	if err != nil {
		t.Fatalf("dial helper server: %v", err)
	}
	defer func() {
		_ = session.Close()
		_ = cleanup()
	}()

	pid := waitForStdioDescendantPID(t, pidFile)
	t.Cleanup(func() {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			t.Errorf("clean leaked descendant %d: %v", pid, err)
		}
	})

	if err := session.Close(); err != nil {
		t.Fatalf("close session: %v", err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("cleanup session process: %v", err)
	}
	if waitForStdioProcessExit(pid, 2*time.Second) {
		return
	}
	t.Fatalf("stdio session descendant %d survived session cleanup", pid)
}

func runStdioProcessServer() {
	descendant := exec.Command(os.Args[0]) //nolint:noctx // the test process must outlive its parent
	descendant.Env = processEnvironment(stdioProcessEnvironment(map[string]string{
		stdioProcessRoleEnv: "descendant",
	}))
	if err := descendant.Start(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "start descendant: %v\n", err)
		os.Exit(2)
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "process-owner-server", Version: "v1"}, nil)
	if err := server.Run(context.Background(), &sdk.StdioTransport{}); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "run MCP server: %v\n", err)
		os.Exit(2)
	}
}

func runStdioProcessDescendant() {
	pidFile := os.Getenv(stdioDescendantPID)
	pendingPIDFile := pidFile + ".pending"
	if err := os.WriteFile(pendingPIDFile, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		os.Exit(2)
	}
	if err := os.Rename(pendingPIDFile, pidFile); err != nil {
		os.Exit(2)
	}
	for {
		time.Sleep(time.Hour)
	}
}

func waitForStdioDescendantPID(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil {
			pid, parseErr := strconv.Atoi(string(data))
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
	t.Fatal("stdio helper did not publish its descendant PID")
	return 0
}

func waitForStdioProcessExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func stdioProcessEnvironment(replacements map[string]string) map[string]string {
	environment := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		environment[key] = value
	}
	for key, value := range replacements {
		environment[key] = value
	}
	return environment
}
