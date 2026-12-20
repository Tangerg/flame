package bootstrap

import (
	"bytes"
	json "encoding/json/v2"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func pluginCLICommand(t *testing.T, runtime *poMCPRuntime) func(...string) []byte {
	t.Helper()
	invoke := pluginCLIInvocation(t, runtime)
	return func(arguments ...string) []byte {
		t.Helper()
		output, stderr, err := invoke(arguments...)
		if err != nil {
			t.Fatalf("CLI %s: %s, %s, %v", strings.Join(arguments[:min(2, len(arguments))], " "), output, stderr, err)
		}
		return output
	}
}

func pluginCLIInvocation(t *testing.T, runtime *poMCPRuntime) func(...string) ([]byte, []byte, error) {
	t.Helper()
	directory := t.TempDir()
	const token = "cli-plugin-acceptance-token"
	discovery := runtime.must(delivery.RuntimeDescribe, struct{}{}, "").(*protocol.DiscoverResponse)
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: runtime.Endpoint(), PluginControl: runtime.PluginControl(), Addr: "127.0.0.1:0", ServerInfo: discovery.ServerInfo, Authentication: mustLocalToken(t, token),
	})
	if err != nil {
		t.Fatal(err)
	}
	remote := httptest.NewServer(server.Handler())
	t.Cleanup(func() {
		remote.Close()
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	config := filepath.Join(directory, "config.yaml")
	if err := os.WriteFile(config, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return func(arguments ...string) ([]byte, []byte, error) {
		t.Helper()
		command := exec.CommandContext(t.Context(), fixturePath("flame"), append([]string{"--config", config, "--runtime-url", remote.URL}, arguments...)...)
		command.Dir = directory
		command.Env = append(os.Environ(), "FLAME_HOME="+filepath.Join(directory, "home"), "FLAME_RUNTIME_TOKEN="+token)
		var stderr bytes.Buffer
		command.Stderr = &stderr
		output, err := command.Output()
		return output, stderr.Bytes(), err
	}
}

func TestExecutableCLIPluginCommandCallsTheHostWithoutAPage(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	runCLI := pluginCLICommand(t, r)
	call := func(request protocol.CallPluginRequest, key string) string {
		t.Helper()
		output := runCLI("plugins", "call", "--request", generatedJSON(t, request).String(), "--command-id", key)
		var reply protocol.CallPluginResponse
		if err := json.Unmarshal(output, &reply, json.RejectUnknownMembers(true)); err != nil || reply.Failure != nil || reply.Output == "" {
			t.Fatalf("CLI lost the private business result: %s, %v", output, err)
		}
		return reply.Output
	}
	creation := call(scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Title: "CLI callback", Instructions: "Complete the original captured work.", Cwd: cfg.defaultWorkspacePath, Cron: "0 0 1 1 *", TimeZone: "UTC"}), "cli_"+strings.Repeat("8", 32))
	var saved testsupport.SchedulesCreateV2Output
	if err := json.Unmarshal([]byte(creation), &saved); err != nil || saved.Id == "" {
		t.Fatalf("CLI did not create the private Schedule: %s, %v", creation, err)
	}
	request := scheduleRunRequest(r, saved.Id)
	key := "cli_" + strings.Repeat("9", 32)
	original := call(request, key)
	var handle testsupport.SchedulesRunNowV2Output
	if err := json.Unmarshal([]byte(original), &handle, json.RejectUnknownMembers(true)); err != nil || handle.SessionId == "" || handle.RunId == "" {
		t.Fatalf("backend callback did not return an accepted Core Run: %s, %v", original, err)
	}
	if replay := call(request, key); replay != original {
		t.Fatalf("CLI repeated the command with a new Run: original=%s replay=%s", original, replay)
	}
	accepted := r.must(delivery.RunsGet, getRunRequest(t, r.api, handle.RunId), "").(*protocol.RunDetail).Run
	if accepted.ID != handle.RunId || accepted.SessionID != handle.SessionId {
		t.Fatalf("private callback receipt differs from the Runtime owner: %+v", accepted)
	}
}

func mustLocalToken(t testing.TB, token string) runtimehttp.Authentication {
	t.Helper()
	authentication, err := runtimehttp.LocalTokenAuthentication(token)
	if err != nil {
		t.Fatal(err)
	}
	return authentication
}
