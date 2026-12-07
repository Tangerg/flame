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

func TestExecutableCLIPluginCommandCallsTheHostWithoutAPage(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	discovery := r.must(delivery.RuntimeDiscover, struct{}{}, "").(*protocol.DiscoverResponse)
	transport, err := runtimehttp.NewServer(runtimehttp.Config{Endpoint: r.Endpoint(), PluginControl: r.PluginControl(), Addr: "127.0.0.1:0", ServerInfo: discovery.ServerInfo, Authentication: mustLocalToken(t, "cli-plugin-acceptance-token")})
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	httpServer := httptest.NewServer(transport.Handler())
	defer httpServer.Close()
	directory := t.TempDir()
	binary := filepath.Join(directory, "flame")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".")
	build.Dir = filepath.Join("..", "..", "..", "apps", "cli")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %s, %v", output, err)
	}
	config := filepath.Join(directory, "config.yaml")
	if err := os.WriteFile(config, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	call := func(request protocol.CallPluginRequest, key string) string {
		t.Helper()
		encoded, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), binary, "--config", config, "--runtime-url", httpServer.URL, "plugins", "call", "--request", string(encoded), "--command-id", key)
		command.Dir = directory
		command.Env = append(os.Environ(), "FLAME_HOME="+filepath.Join(directory, "home"), "FLAME_RUNTIME_TOKEN=cli-plugin-acceptance-token")
		var stderr bytes.Buffer
		command.Stderr = &stderr
		output, err := command.Output()
		if err != nil {
			t.Fatalf("CLI business command: %s, %s, %v", output, stderr.String(), err)
		}
		var reply protocol.CallPluginResponse
		if err := json.Unmarshal(output, &reply, json.RejectUnknownMembers(true)); err != nil || reply.Failure != nil || reply.Output == "" {
			t.Fatalf("CLI lost the private business result: %s, %v", output, err)
		}
		return reply.Output
	}
	creation := call(scheduleCreateRequest(r, testsupport.SchedulesDraft{Title: "CLI callback", Instructions: "Complete the original captured work.", Cwd: cfg.defaultWorkspacePath, Cron: "0 0 1 1 *", TimeZone: "UTC"}), "cli_"+strings.Repeat("8", 32))
	var saved testsupport.SchedulesCreateV2OutputScheduleSnapshot
	if err := json.Unmarshal([]byte(creation), &saved); err != nil || saved.Id == "" {
		t.Fatalf("CLI did not create the private Schedule: %s, %v", creation, err)
	}
	request := scheduleRunRequest(r, saved.Id)
	key := "cli_" + strings.Repeat("9", 32)
	original := call(request, key)
	var handle testsupport.SchedulesRunNowV2OutputSchedulingRunReference
	if err := json.Unmarshal([]byte(original), &handle, json.RejectUnknownMembers(true)); err != nil || handle.SessionId == "" || handle.RunId == "" {
		t.Fatalf("backend callback did not return an accepted Core Run: %s, %v", original, err)
	}
	if replay := call(request, key); replay != original {
		t.Fatalf("CLI repeated the command with a new Run: original=%s replay=%s", original, replay)
	}
	accepted := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: handle.RunId}, "").(*protocol.RunRef)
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
