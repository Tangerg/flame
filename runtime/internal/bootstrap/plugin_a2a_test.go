package bootstrap

import (
	json "encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func TestA2AInstalledConnectorOwnsConfigurationAndAvailability(t *testing.T) {
	t.Setenv("A2A_AGENTS", "invalid parent configuration")
	r := poMCPOpen(t, testRuntimeConfig(t))
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "a2a"))
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "a2a"}
	r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 4 })
	contract, err := plugincontract.ParseCapability([]byte(testsupport.A2ACapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	call := protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID,
			Digest:         installed.Selected.Digest,
			Contribution:   "remote-agents",
			Contract:       contract.Identity().String(),
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			Method:         testsupport.A2AAgentsV1Method,
		},
		Input: `{}`,
	}
	result := r.must(delivery.PluginsCall, call, "").(*protocol.CallPluginResponse)
	var agents struct {
		Agents []struct {
			Name string `json:"name"`
		} `json:"agents"`
	}
	if result.Failure != nil || json.Unmarshal([]byte(result.Output), &agents) != nil || len(agents.Agents) != 0 {
		t.Fatalf("parent configuration became installation authority: %+v", result)
	}
	for _, refuse := range []struct{ method, input, code string }{
		{testsupport.A2ASendV1Method, `{"agent":"missing","message":"hello"}`, "agent_unconfigured"},
		{testsupport.A2ACancelV1Method, `{"requestId":"missing-task"}`, "task_unavailable"},
	} {
		t.Run(refuse.code, func(t *testing.T) {
			request := call
			request.Route.Method, request.Input = refuse.method, refuse.input
			requireReplayablePluginRefusal(t, r, request, refuse.code)
		})
	}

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
	call.Route.Method, call.Input = testsupport.A2ASendV1Method, `{"agent":"research","message":"hello"}`
	result = r.must(delivery.PluginsCall, call, "send-through-a2a-gateway").(*protocol.CallPluginResponse)
	var send testsupport.A2ASendV1OutputWireResult
	if result.Failure != nil || json.Unmarshal([]byte(result.Output), &send) != nil || send.TaskId == nil || *send.TaskId != "gateway-task" {
		t.Fatalf("installed send did not reach the configured gateway: %+v", result)
	}

	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-a2a")
	r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 0 })
	call.Route.Method, call.Input = testsupport.A2AAgentsV1Method, `{}`
	response := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, call, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if response.Failure == nil {
		t.Fatal("disabled connector accepted a new call")
	}
}
