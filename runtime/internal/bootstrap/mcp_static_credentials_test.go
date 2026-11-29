package bootstrap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func TestMCPHTTPChallengeReportsTheRequiredAction(t *testing.T) {
	cases := []struct {
		name          string
		authorization string
		probe         protocol.MCPTestOutcome
		state         protocol.MCPServerStateType
		problem       protocol.MCPStatusProblemType
	}{
		{
			name: "static", authorization: "Bearer expired-fixture",
			probe: protocol.MCPTestFailed, state: protocol.MCPServerFailed, problem: protocol.MCPStatusConfigurationFailed,
		},
		{
			name:  "interactive",
			probe: protocol.MCPTestAuthorizationRequired, state: protocol.MCPServerNeedsAuth, problem: protocol.MCPStatusAuthorizationRequired,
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
			r := poMCPOpen(t, poMCPConfig(t))
			installExternalConnector(r)
			candidate := protocol.MCPServerCandidate{
				Name: "credential-fixture", Enabled: true,
				Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: upstream.URL},
				HandshakeTimeout: protocol.MCPHandshakeTimeout{Type: protocol.MCPHandshakeUnbounded},
			}
			if test.authorization != "" {
				candidate.Connection.Authorization = &protocol.MCPAuthorizationChange{Type: protocol.MCPSecretSet, Value: test.authorization}
			}
			probe, err := r.api.TestMCPServer(t.Context(), candidate)
			if err != nil || probe.Outcome != test.probe {
				t.Fatalf("probe outcome = %+v, %v; want %s", probe, err, test.probe)
			}
			server := r.createUserServer(candidate, "save-credential-fixture")
			for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
				page, err := r.api.ListMCPServers(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range page.Data {
					if entry.ID != server || (entry.Status.Type != protocol.MCPServerFailed && entry.Status.Type != protocol.MCPServerNeedsAuth) {
						continue
					}
					if entry.Status.Type != test.state || entry.Status.Error == nil || entry.Status.Error.Type != test.problem {
						t.Fatalf("connection status = %+v, want %s with %s", entry.Status, test.state, test.problem)
					}
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatal("connection did not settle")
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
	cfg := poMCPConfig(t)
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
	candidate := protocol.MCPServerCandidate{
		Name: "probe-recipient", Enabled: true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: upstream.URL + resource},
		HandshakeTimeout: protocol.MCPHandshakeTimeout{Type: protocol.MCPHandshakeUnbounded},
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
	r.must(delivery.MCPServersReconnect, protocol.MCPServerRequest{Server: server}, "connect-with-issued-grant")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	result, err := r.api.TestMCPServer(ctx, candidate)
	if err != nil || result.Outcome != protocol.MCPTestReachable {
		t.Errorf("matching probe = %+v, %v; want reachable", result, err)
	}
	candidate.Connection.URL = upstream.URL + differentResource
	result, err = r.api.TestMCPServer(ctx, candidate)
	if err != nil || result.Outcome != protocol.MCPTestAuthorizationRequired {
		t.Errorf("different recipient probe = %+v, %v; want authorization required", result, err)
	}
}
