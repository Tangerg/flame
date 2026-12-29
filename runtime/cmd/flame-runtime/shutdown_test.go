//go:build darwin || linux

package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"golang.org/x/sys/unix"
)

// The fixture holds the configured runner's exit after the real daemon finishes.
const runnerExitGate = `#!/bin/sh
"$FLAME_TEST_RUNNER" "$@" &
runner=$!
trap '
    kill -TERM "$runner"
    wait "$runner" || exit "$?"
    exec 3<"$FLAME_TEST_RUNNER_RELEASE"
    : > "$FLAME_TEST_RUNNER_JOINED"
    read -r release <&3
    exit "$?"
' INT TERM
wait "$runner"
`

func TestForegroundShutdownJoinsTheOriginalRunner(t *testing.T) {
	const (
		readyTimeout      = 30 * time.Second
		observationWindow = 11 * time.Second
		exitTimeout       = 15 * time.Second
	)
	root := disttest.TempDirectory(t)
	deployment, err := localruntime.DistributionAt(root)
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(root, "flame-runtime")
	build := exec.CommandContext(t.Context(), "go", "build", "-mod=readonly", "-o", program, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Runtime: %v\n%s", err, output)
	}
	if err := testsupport.PrepareRuntimeCompanions(t.Context(), deployment); err != nil {
		t.Fatal(err)
	}
	packaged := testsupport.CurrentDistribution(t).PluginDirectory()
	const plugin = "usagereports"
	if err := os.CopyFS(filepath.Join(deployment.PluginDirectory(), plugin), os.DirFS(filepath.Join(packaged, plugin))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deployment.PluginDirectory(), "preset.json"), []byte(`{"packages":{"usagereports":true},"providers":[],"workspaceTools":"read-only"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := deployment.RunnerExecutable()
	daemon := filepath.Join(root, "frame-runner-daemon")
	if err := os.Rename(runner, daemon); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runner, []byte(runnerExitGate), 0o700); err != nil {
		t.Fatal(err)
	}
	releasePath := filepath.Join(root, "release")
	if err := unix.Mkfifo(releasePath, 0o600); err != nil {
		t.Fatal(err)
	}
	gate, err := os.OpenFile(releasePath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Close()
	release := sync.OnceFunc(func() {
		if _, err := gate.WriteString("release\n"); err != nil {
			t.Error(err)
		}
	})
	joined := filepath.Join(root, "runner-joined")
	logPath := filepath.Join(root, "runtime.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	command := exec.Command(program)
	command.Dir, command.Stderr = root, log
	command.Env = []string{
		"HOME=" + root, "PATH=" + os.Getenv("PATH"),
		localruntime.ProductRootVariable + "=" + filepath.Join(root, "state"),
		"FLAME_PROVIDER=anthropic", "FLAME_MODEL=claude-opus-5",
		"FLAME_APIKEY=qualification-key", "FLAME_BASEURL=http://127.0.0.1:1",
		"FLAME_SERVER_LISTEN=127.0.0.1:0", "FLAME_SERVER_LOCALTOKENPATH=" + filepath.Join(root, "runtime-token"),
		"OTEL_SDK_DISABLED=true",
		"FLAME_TEST_RUNNER=" + daemon, "FLAME_TEST_RUNNER_JOINED=" + joined,
		"FLAME_TEST_RUNNER_RELEASE=" + releasePath,
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	var exitErr error
	exited := make(chan struct{})
	go func() {
		exitErr = command.Wait()
		close(exited)
	}()
	defer func() {
		release()
		select {
		case <-exited:
			return
		default:
		}
		_ = command.Process.Signal(os.Interrupt)
		select {
		case <-exited:
		case <-time.After(exitTimeout):
			_ = command.Process.Kill()
			<-exited
		}
	}()
	diagnostics := func() string {
		body, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	ready, cancel := context.WithTimeout(t.Context(), readyTimeout)
	defer cancel()
	var address string
	waitForShutdownMilestone(t, ready, exited, diagnostics, func() bool {
		_, line, found := strings.Cut(diagnostics(), runtimeLogPrefix+" http listening on ")
		address, _, _ = strings.Cut(line, "\n")
		return found && address != ""
	})
	endpoint := "http://" + address
	token, err := localruntime.ReadToken(filepath.Join(root, "runtime-token"))
	if err != nil {
		t.Fatal(err)
	}
	client, err := runtimeclient.Connect(ready, runtimeclient.RemoteConfig{Endpoint: endpoint, Token: token.Value()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	waitForShutdownMilestone(t, ready, exited, diagnostics, func() bool {
		backends, err := client.ListBackends(ready, protocol.PageQuery{})
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(backends.Data, func(backend protocol.BackendStatus) bool { return backend.State == protocol.BackendRunning })
	})
	if err := command.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	waitForShutdownMilestone(t, ready, exited, diagnostics, func() bool {
		_, err := os.Stat(joined)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return err == nil
	})
	select {
	case <-exited:
		t.Fatalf("Runtime left before its original runner exited: %v\n%s", exitErr, diagnostics())
	case <-time.After(observationWindow):
	}
	live, cancelLive := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelLive()
	request, err := http.NewRequestWithContext(live, http.MethodGet, endpoint+"/health/live", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("listener returned %s while the runner was finishing", response.Status)
	}
	request, err = http.NewRequestWithContext(live, http.MethodGet, endpoint+"/health/ready", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var state runtimehttp.ReadinessStatus
	if err := json.UnmarshalRead(response.Body, &state); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusServiceUnavailable || state.Ready || state.State != "draining" {
		t.Fatalf("draining runtime advertised new work: %s %+v", response.Status, state)
	}
	release()
	select {
	case <-exited:
		if exitErr != nil {
			t.Fatalf("wait for Runtime: %v\n%s", exitErr, diagnostics())
		}
	case <-time.After(exitTimeout):
		t.Fatalf("Runtime stayed alive after its runner exited\n%s", diagnostics())
	}
}

func waitForShutdownMilestone(t *testing.T, ctx context.Context, exited <-chan struct{}, diagnostics func() string, ready func() bool) {
	t.Helper()
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for !ready() {
		select {
		case <-exited:
			t.Fatalf("Runtime exited before the expected milestone\n%s", diagnostics())
		case <-ctx.Done():
			t.Fatalf("wait for Runtime milestone: %v\n%s", ctx.Err(), diagnostics())
		case <-ticker.C:
		}
	}
}
