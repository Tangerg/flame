package runtimefixture

import (
	"bufio"
	"bytes"
	json "encoding/json/v2"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
)

// Service is one running Runtime: how a client reaches it and where it keeps its data.
type Service struct {
	runtimeclient.RemoteConfig
	Data localruntime.DataDirectory
}

// StartService runs the packaged executable on a kernel-assigned loopback port.
// Its data, user configuration and lifetime belong to this test.
func StartService(t *testing.T, workspace string, environment []string, executables ...string) Service {
	t.Helper()
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		t.Fatal(err)
	}
	home := disttest.TempDirectory(t)
	directory, err := localruntime.DataDirectoryUnder(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(executables) > 0 {
		if err := os.MkdirAll(directory.Path(), 0o700); err != nil {
			t.Fatal(err)
		}
		programs, err := json.Marshal(executables)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory.Path(), "config.yaml"), []byte("mcp:\n  executables: "+string(programs)+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(filepath.Join(deployment.Directory(), "flame-runtime"))
	cmd.Dir = t.TempDir()
	cmd.Env = append(append([]string{}, environment...),
		"FLAME_HOME="+home, "HOME="+workspace, "USERPROFILE="+workspace,
		"FLAME_SERVER_LISTEN=127.0.0.1:0", "FLAME_SERVER_LOCALTOKENPATH="+directory.LocalTokenPath(), "OTEL_SDK_DISABLED=true")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ready := make(chan string, 1)
	done := make(chan struct{})
	var diagnostics bytes.Buffer
	var result error
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(io.TeeReader(stderr, &diagnostics))
		for scanner.Scan() {
			if _, address, ok := strings.Cut(scanner.Text(), " http listening on "); ok {
				ready <- "http://" + strings.TrimSpace(address)
			}
		}
		result = cmd.Wait()
		if err := scanner.Err(); err != nil && result == nil {
			result = fmt.Errorf("read Runtime diagnostics: %w", err)
		}
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-done:
			if result != nil {
				t.Errorf("Runtime exited: %v\n%s", result, &diagnostics)
			} else if t.Failed() {
				t.Logf("Runtime diagnostics:\n%s", &diagnostics)
			}
		case <-time.After(15 * time.Second):
			_ = cmd.Process.Kill()
			<-done
			t.Errorf("Runtime shutdown timed out\n%s", &diagnostics)
		}
	})
	select {
	case endpoint := <-ready:
		token, err := localruntime.ReadToken(directory.LocalTokenPath())
		if err != nil {
			t.Fatal(err)
		}
		return Service{RemoteConfig: runtimeclient.RemoteConfig{Endpoint: endpoint, Token: token.Value()}, Data: directory}
	case <-done:
		t.Fatalf("Runtime exited before listening: %v\n%s", result, &diagnostics)
	case <-time.After(30 * time.Second):
		t.Fatal("Runtime did not publish its listening address")
	}
	return Service{}
}
