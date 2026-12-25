package bootstrap

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPServerTestFindsWhatItsConnectionFinds(t *testing.T) {
	challenge := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="fixture"`)
		w.WriteHeader(http.StatusUnauthorized)
	}
	remote := poMCPRemoteHandler(t, "record")
	silent := func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if bytes.Contains(body, []byte(`"tools/list"`)) {
			<-req.Context().Done()
			return
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		remote.ServeHTTP(w, req)
	}
	cases := []struct {
		name          string
		remote        http.HandlerFunc
		authorization string
		handshakeMS   duration.PositiveMilliseconds
		state         protocol.MCPServerState
		problem       protocol.MCPStatusProblemType
	}{
		{
			name: "refused static credential", remote: challenge, authorization: "Bearer expired-fixture", handshakeMS: 5000,
			state: protocol.MCPServerFailed, problem: protocol.MCPStatusConfigurationFailed,
		},
		{
			name: "required sign-in", remote: challenge, handshakeMS: 5000,
			state: protocol.MCPServerAuthorizationRequired, problem: protocol.MCPStatusAuthorizationRequired,
		},
		{
			name: "tools that are never listed", remote: silent, handshakeMS: 500,
			state: protocol.MCPServerFailed, problem: protocol.MCPStatusTimedOut,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if supplied := r.Header.Get("Authorization"); supplied != test.authorization {
					t.Errorf("upstream received Authorization %q, want %q", supplied, test.authorization)
				}
				test.remote(w, r)
			}))
			t.Cleanup(upstream.Close)
			r := poMCPOpen(t, testRuntimeConfig(t))
			installExternalConnector(r)
			candidate := protocol.MCPServerDraft{
				Name: "credential-fixture", Enabled: true,
				Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: upstream.URL},
				HandshakeMS: test.handshakeMS,
			}
			if test.authorization != "" {
				candidate.Connection.Authorization = &protocol.SecretEdit{Op: protocol.SecretSet, Value: new(test.authorization)}
			}
			tested, err := r.api.command[*protocol.MCPStatus](t.Context(), "mcp.test", protocol.TestMCPServerRequest{Draft: &candidate})
			if err != nil || tested.State != test.state || tested.Problem == nil || tested.Problem.Code != string(test.problem) {
				t.Fatalf("the test found %+v, %v; want %s with %s", tested, err, test.state, test.problem)
			}
			server := r.createUserServer(candidate, "save-credential-fixture")
			connected := r.waitServerState(t.Context(), server, protocol.MCPServerFailed, protocol.MCPServerAuthorizationRequired)
			if !reflect.DeepEqual(connected.MCPStatus, *tested) {
				t.Fatalf("the connection found %+v, its test %+v", connected.MCPStatus, *tested)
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

	result, err := r.api.command[*protocol.MCPStatus](ctx, "mcp.test", protocol.TestMCPServerRequest{Draft: &candidate})
	if err != nil || result.State != protocol.MCPServerReady {
		t.Errorf("matching probe = %+v, %v; want ready", result, err)
	}
	candidate.Connection.URL = upstream.URL + differentResource
	result, err = r.api.command[*protocol.MCPStatus](ctx, "mcp.test", protocol.TestMCPServerRequest{Draft: &candidate})
	if err != nil || result.State != protocol.MCPServerAuthorizationRequired {
		t.Errorf("different recipient probe = %+v, %v; want authorization required", result, err)
	}

	updateExternalConnector(r, connector)
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
}
