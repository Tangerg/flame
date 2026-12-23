package bootstrap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPHTTPChallengeReportsTheRequiredAction(t *testing.T) {
	cases := []struct {
		name          string
		authorization string
		probe         protocol.ProbeState
		state         protocol.MCPServerState
		problem       protocol.MCPStatusProblemType
	}{
		{
			name: "static", authorization: "Bearer expired-fixture",
			probe: protocol.ProbeFailed, state: protocol.MCPServerFailed, problem: protocol.MCPStatusConfigurationFailed,
		},
		{
			name:  "interactive",
			probe: protocol.ProbeInvalidCredentials, state: protocol.MCPServerAuthorizationRequired, problem: protocol.MCPStatusAuthorizationRequired,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if supplied := r.Header.Get("Authorization"); supplied != test.authorization {
					t.Errorf("upstream received Authorization %q, want %q", supplied, test.authorization)
				}
				w.Header().Set("WWW-Authenticate", `Bearer realm="fixture"`)
				w.WriteHeader(http.StatusUnauthorized)
			}))
			t.Cleanup(upstream.Close)
			r := poMCPOpen(t, testRuntimeConfig(t))
			installExternalConnector(r)
			candidate := protocol.MCPServerDraft{
				Name: "credential-fixture", Enabled: true,
				Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: upstream.URL},
				HandshakeMS: 5000,
			}
			if test.authorization != "" {
				candidate.Connection.Authorization = &protocol.SecretEdit{Op: protocol.SecretSet, Value: new(test.authorization)}
			}
			probe, err := r.api.command[*protocol.Probe](t.Context(), "mcp.test", protocol.TestMCPServerRequest{Draft: &candidate})
			if err != nil || probe.State != test.probe {
				t.Fatalf("probe outcome = %+v, %v; want %s", probe, err, test.probe)
			}
			server := r.createUserServer(candidate, "save-credential-fixture")
			status := r.waitServerState(t.Context(), server, protocol.MCPServerFailed, protocol.MCPServerAuthorizationRequired)
			if status.State != test.state || status.Problem == nil || status.Problem.Code != string(test.problem) {
				t.Fatalf("connection status = %+v, want %s with %s", status, test.state, test.problem)
			}
		})
	}
}

func TestMCPProbeUsesOnlyTheMatchingOAuthRecipient(t *testing.T) {
	const accessToken = "fixture-issued-access"
	const resource = "/mcp"
	const differentResource = "/other"
	handler := poMCPRemoteHandler(t, "record")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		authorization := req.Header.Get("Authorization")
		if req.URL.Path == resource && authorization == "Bearer "+accessToken {
			handler.ServeHTTP(w, req)
			return
		}
		if req.URL.Path == differentResource && authorization != "" {
			t.Error("probe sent an OAuth token to a different recipient")
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="fixture"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(upstream.Close)

	ctx := t.Context()
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	connector := installExternalConnector(r)
	installation, err := identity.ParseInstallation(connector.ID)
	if err != nil {
		t.Fatal(err)
	}
	source, err := mcpserver.ConnectorSource(installation)
	if err != nil {
		t.Fatal(err)
	}
	candidate := protocol.MCPServerDraft{
		Name: "probe-recipient", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: upstream.URL + resource},
		HandshakeMS: 5000,
	}
	server := r.createUserServer(candidate, "configure-probe-recipient")
	target := mcpserver.OAuthTarget{Source: source, Name: testsupport.ServerName(candidate.Name), URL: candidate.Connection.URL}
	credentials := cfg.stores.MCPAuthorization()
	claim, err := credentials.BeginOAuthExchange(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	payload := fmt.Appendf(nil, `{"config":{"clientId":"fixture","authUrl":%q,"tokenUrl":%q,"redirectUrl":%q},"token":{"accessToken":%q,"tokenType":"Bearer"}}`,
		upstream.URL+"/authorize", upstream.URL+"/token", upstream.URL+"/callback", accessToken)
	if _, err := credentials.CommitOAuthGrant(ctx, target.ID(), claim, payload); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.MCPServersReconnect, r.serverTarget(server), "connect-with-issued-grant")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	result, err := r.api.command[*protocol.Probe](ctx, "mcp.test", protocol.TestMCPServerRequest{Draft: &candidate})
	if err != nil || result.State != protocol.ProbeReachable {
		t.Errorf("matching probe = %+v, %v; want reachable", result, err)
	}
	candidate.Connection.URL = upstream.URL + differentResource
	result, err = r.api.command[*protocol.Probe](ctx, "mcp.test", protocol.TestMCPServerRequest{Draft: &candidate})
	if err != nil || result.State != protocol.ProbeInvalidCredentials {
		t.Errorf("different recipient probe = %+v, %v; want authorization required", result, err)
	}

	updateExternalConnector(r, connector)
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
}
