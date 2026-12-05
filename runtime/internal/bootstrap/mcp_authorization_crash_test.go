package bootstrap

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
)

const externalAuthorizationCrashHome = "FLAME_TEST_MCP_AUTH_CRASH_HOME"
const externalAuthorizationCrashRunner = "FLAME_TEST_MCP_AUTH_CRASH_RUNNER"
const externalAuthorizationCrashEndpoint = "FLAME_TEST_MCP_AUTH_CRASH_ENDPOINT"

func externalMCPRestartConfig(t *testing.T, data, runnerDir string) assemblyConfig {
	t.Helper()
	cfg := poMCPConfig(t)
	store, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: data, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	cfg.processRunner = testsupport.NewProcessRunner(t, cfg.deployment, runnerDir)
	cfg.stores = store
	cfg.providerRegistry = store.Providers
	return cfg
}

func TestExternalAuthorizationCrashChild(t *testing.T) {
	data := os.Getenv(externalAuthorizationCrashHome)
	if data == "" {
		return
	}
	cfg := externalMCPRestartConfig(t, data, os.Getenv(externalAuthorizationCrashRunner))
	r := poMCPOpen(t, cfg)
	installExternalConnector(r)
	serverID := r.createUserServer(protocol.MCPServerCandidate{
		Name: "interrupted", Enabled: true, Connection: protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: os.Getenv(externalAuthorizationCrashEndpoint) + "/mcp"},
		HandshakeSeconds: 0,
	}, "create-server")
	r.waitServerState(t.Context(), serverID.Origin, serverID.Name, protocol.MCPServerNeedsAuth)
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, protocol.CreateMCPAuthorizationAttemptRequest{Server: serverID},
		"authorize-before-crash").(*protocol.MCPAuthorizationAttemptRef)
	attempt, err := r.api.GetMCPAuthorizationAttempt(t.Context(), ref.AttemptID)
	if err != nil {
		t.Fatal(err)
	}
	if attempt.Status.Type != protocol.MCPAuthorizationAttemptPending {
		t.Fatalf("unexpected starting state: %s", attempt.Status.Type)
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
	data := testsupport.TempDirectory(t)
	runnerDir := testsupport.TempDirectory(t)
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
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestExternalAuthorizationCrashChild$", "-test.timeout=30s")
	child.Env = testsupport.CrashHelperEnvironment(t, externalAuthorizationCrashHome+"="+data, externalAuthorizationCrashEndpoint+"="+remote.URL, externalAuthorizationCrashRunner+"="+runnerDir)
	child.WaitDelay = 3 * time.Second
	log, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != commandCrashExit {
		t.Fatalf("child did not stop after durable admission: %v: %s", err, log)
	}
	id, err := os.ReadFile(filepath.Join(data, "attempt-id"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := externalMCPRestartConfig(t, data, runnerDir)
	restored := poMCPOpen(t, cfg)
	attempt := awaitMCPAuthorization(t, restored, string(id))
	if attempt.Status.Type != protocol.MCPAuthorizationAttemptUnconfirmed || attempt.FinishedAt == nil {
		t.Fatalf("restored authorization = %+v", attempt)
	}
}
