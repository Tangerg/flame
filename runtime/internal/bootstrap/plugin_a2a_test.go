package bootstrap

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestA2AInstalledConnectorOwnsConfigurationAndAvailability(t *testing.T) {
	t.Setenv("A2A_AGENTS", "invalid parent configuration")
	r := poMCPOpen(t, testRuntimeConfig(t))
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "a2a"))
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "a2a"}
	r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 4 })
	makeRequest := installedCapabilityRequests(t, installed, "remote-agents", testsupport.A2ACapabilityJSON)
	list := makeRequest(testsupport.A2AAgentsV1Method, testsupport.A2AAgentsV1Input{})
	agents := pluginOutput[testsupport.A2AAgentsV1Output](r, list, "")
	if len(agents.Agents) != 0 {
		t.Fatalf("parent configuration became installation authority: %+v", agents)
	}
	missing := makeRequest(testsupport.A2ASendV1Method, testsupport.A2ASendV1Input{Agent: "missing", Message: "hello"})
	requireReplayablePluginRefusal(t, r, missing, "agent_unconfigured")
	cancel := makeRequest(testsupport.A2ACancelV1Method, testsupport.A2ACancelV1Input{RequestId: "missing-task"})
	requireReplayablePluginRefusal(t, r, cancel, "task_unavailable")

	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var err error
		switch request.Method + " " + request.URL.Path {
		case "GET /card":
			_, err = fmt.Fprintf(w, `{"supportedInterfaces":[{"url":%q,"protocolBinding":"HTTP+JSON","protocolVersion":"1.0"}]}`, "http://"+request.Host+"/gateway?route=approved")
		case "POST /gateway/message:send":
			if request.URL.RawQuery != "route=approved" {
				t.Error("installed connector lost the gateway route")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, err = io.WriteString(w, `{"task":{"id":"gateway-task","contextId":"gateway-context","status":{"state":"TASK_STATE_WORKING"}}}`)
		default:
			t.Errorf("unexpected gateway request %s %s", request.Method, request.URL.Path)
			http.NotFound(w, request)
		}
		if err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(gateway.Close)
	configuration := fmt.Sprintf(`[{"name":"research","cardUrl":%q}]`, gateway.URL+"/card")
	r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		InstallationID: installed.ID,
		Digest:         installed.Selected.Digest,
		ValueChanges:   map[string]protocol.PluginValueChange{"agents": {Type: protocol.PluginValueSet, Value: &configuration}},
	}, "configure-a2a-gateway")
	r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 4 })
	request := makeRequest(testsupport.A2ASendV1Method, testsupport.A2ASendV1Input{Agent: "research", Message: "hello"})
	send := pluginOutput[testsupport.A2ASendV1Output](r, request, "send-through-a2a-gateway")
	if send.TaskId == nil || *send.TaskId != "gateway-task" {
		t.Fatalf("installed send did not reach the configured gateway: %+v", send)
	}

	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-a2a")
	r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 0 })
	response := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, list, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if response.Failure == nil {
		t.Fatal("disabled connector accepted a new call")
	}
}
