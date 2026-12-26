package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/testsupport"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const externalAuthorizationCrashHome = "FLAME_TEST_MCP_AUTH_CRASH_HOME"
const externalAuthorizationCrashRunner = "FLAME_TEST_MCP_AUTH_CRASH_RUNNER"
const externalAuthorizationCrashEndpoint = "FLAME_TEST_MCP_AUTH_CRASH_ENDPOINT"

func TestExternalAuthorizationCrashChild(t *testing.T) {
	data := os.Getenv(externalAuthorizationCrashHome)
	if data == "" {
		return
	}
	cfg := testRuntimeConfigAt(t, data, os.Getenv(externalAuthorizationCrashRunner))
	r := poMCPOpen(t, cfg)
	installExternalConnector(r)
	serverName := r.createUserServer(protocol.MCPServerDraft{
		Name: "interrupted", Enabled: true, Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: os.Getenv(externalAuthorizationCrashEndpoint) + "/mcp"},
		HandshakeMS: 5000,
	}, fixtureCommandKey("create-server"))
	r.waitServerState(t.Context(), serverName, protocol.MCPServerAuthorizationRequired)
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, r.serverTarget(serverName),
		"authorize-before-crash").(*protocol.MCPAuthorization)
	attempt, err := r.authorization(t.Context(), ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	if attempt.State != protocol.MCPAuthorizationPending {
		t.Fatalf("unexpected starting state: %s", attempt.State)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, os.Getenv(externalAuthorizationCrashEndpoint)+"/observed", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("observe authorization transport: %s", res.Status)
	}
	if err := os.WriteFile(filepath.Join(data, "attempt-id"), []byte(attempt.ID), 0600); err != nil {
		t.Fatal(err)
	}
	os.Exit(commandCrashExit)
}

func TestCrashDuringExternalAuthorizationRestoresUnconfirmedReceipt(t *testing.T) {
	data := disttest.TempDirectory(t)
	runnerDir := disttest.TempDirectory(t)
	testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)
	observed := make(chan struct{})
	startedDiscovery := sync.OnceFunc(func() { close(observed) })
	release := make(chan struct{})
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mcp":
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="http://`+r.Host+`/metadata"`)
			w.WriteHeader(http.StatusUnauthorized)
		case "/observed":
			select {
			case <-observed:
			case <-r.Context().Done():
			}
		case "/metadata":
			startedDiscovery()
			select {
			case <-r.Context().Done():
			case <-release:
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer func() { close(release); remote.Close() }()
	requireCrash(t, "TestExternalAuthorizationCrashChild", externalAuthorizationCrashHome+"="+data, externalAuthorizationCrashEndpoint+"="+remote.URL, externalAuthorizationCrashRunner+"="+runnerDir)
	id, err := os.ReadFile(filepath.Join(data, "attempt-id"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfigAt(t, data, runnerDir)
	restored := poMCPOpen(t, cfg)
	attempt := awaitMCPAuthorization(t, restored, string(id))
	if attempt.State != protocol.MCPAuthorizationFailed || attempt.Problem == nil || attempt.Problem.Code != protocol.ErrOutcomeUnknown.Code() || attempt.FinishedAt == nil {
		t.Fatalf("restored authorization = %+v", attempt)
	}
}
