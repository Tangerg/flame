package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/config"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/managed"
	"github.com/Tangerg/scope/core/chat"
)

func openProtocolRuntime(t *testing.T, model chat.Model) (*Instance, *protocolFixture, *persistence.Bundle) {
	t.Helper()
	stores := openProtocolStores(t)
	cfg := protocolRuntimeConfig(t, stores, model)
	host, api := buildProtocolRuntime(t, cfg)
	return host, api, stores
}

func openProtocolStores(t *testing.T) *persistence.Bundle {
	t.Helper()
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: os.Getenv("FLAME_HOME"), ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatalf("open persistence: %v", err)
	}
	return stores
}

func testDistributionPreset(t *testing.T) distributionPreset {
	t.Helper()
	preset, err := readDistributionPreset(testsupport.CurrentDistribution(t).PluginDirectory())
	if err != nil {
		t.Fatal(err)
	}
	return preset
}

func protocolRuntimeConfig(t *testing.T, stores *persistence.Bundle, model chat.Model) assemblyConfig {
	t.Helper()
	runner := testsupport.NewProcessRunner(t, testsupport.CurrentDistribution(t), disttest.TempDirectory(t))
	return protocolRuntimeConfigWithRunner(t, stores, model, runner)
}

func protocolRuntimeConfigWithRunner(t *testing.T, stores *persistence.Bundle, model chat.Model, runner *managed.Supervisor) assemblyConfig {
	t.Helper()
	return protocolHostConfig(t, stores, scriptedProviders{model: model}, runner)
}

func protocolHostConfig(t *testing.T, stores *persistence.Bundle, providers modelProviders, runner *managed.Supervisor) assemblyConfig {
	t.Helper()
	cfg := composeConfig(
		config.Settings{DefaultSelection: testsupport.MustModelSelection("anthropic", "claude-test")},
		stores,
		"sha256:0000000000000000000000000000000000000000000000000000000000000000",
		testsupport.CurrentDistribution(t),
		testDistributionPreset(t),
	)
	cfg.modelProviders = providers
	cfg.userHome = stores.DataDirectory
	cfg.defaultWorkspacePath = stores.DataDirectory
	cfg.processRunner = runner
	return cfg
}

func buildProtocolRuntime(t *testing.T, cfg assemblyConfig) (*Instance, *protocolFixture) {
	t.Helper()
	host := assembleTestRuntime(t, cfg)
	return host, serveProtocolRuntime(t, host)
}

func serveProtocolRuntime(t *testing.T, host *Instance) *protocolFixture {
	t.Helper()
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Errorf("close protocol runtime: %v", err)
		}
	})
	return startTestRuntime(t, host)
}

const testBuild = "0.0.0-test"

func bindTestEndpoint(t *testing.T, host *Instance) *protocolFixture {
	t.Helper()
	if err := host.bindEndpoint(testBuild); err != nil {
		t.Fatalf("bind Runtime endpoint: %v; close: %v", err, host.Close())
	}
	return &protocolFixture{host: host}
}

func startTestRuntime(t *testing.T, host *Instance) *protocolFixture {
	t.Helper()
	api := bindTestEndpoint(t, host)
	if err := host.publishHostServices(); err != nil {
		t.Fatalf("publish host services: %v; close: %v", err, host.Close())
	}
	if err := host.recoverExecutions(t.Context()); err != nil {
		t.Fatalf("recover uncertain executions: %v; close: %v", err, host.Close())
	}
	return api
}

func assembleTestRuntime(t *testing.T, cfg assemblyConfig) *Instance {
	t.Helper()
	host, _ := assembleTestRuntimeWithFramework(t, cfg)
	return host
}

func assembleTestRuntimeWithFramework(t *testing.T, cfg assemblyConfig) (*Instance, framehost.Host) {
	t.Helper()
	var framework framehost.Host
	host, err := assemble(t.Context(), cfg, newRuntimeLifetime(t.Context(), cfg.resources), func(ctx context.Context, deps toolEnvironmentDependencies) (toolEnvironment, error) {
		framework = deps.framework.host
		return buildToolEnvironment(ctx, deps)
	})
	if err != nil {
		t.Fatalf("build runtime: %v", err)
	}
	if recoverStartupErr := host.application.recoverStartup(t.Context()); recoverStartupErr != nil {
		t.Fatalf("recover runtime: %v; close: %v", recoverStartupErr, host.Close())
	}
	return host, framework
}

func waitForSignal(t *testing.T, signal <-chan struct{}, phase string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatalf("timed out waiting for %s", phase)
	}
}

func requireRestoredSession(t *testing.T, ctx context.Context, api *protocolFixture, previous protocol.SessionView) {
	t.Helper()
	window := protocol.GetSessionSnapshotRequest{SessionID: previous.Info.ID}
	restored, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", window)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(previous, *restored) {
		t.Fatalf("committed session changed across restart: before=%+v after=%+v", previous, *restored)
	}
}

func runtimeHTTPHandler(t *testing.T, host *Instance, roots ...string) http.Handler {
	t.Helper()
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(), Addr: "127.0.0.1:0", LocalToken: testRuntimeHTTPToken, WorkspaceRoots: roots,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	return server.Handler()
}

const testRuntimeHTTPToken = "runtime-http-test-token"

func serveRuntimeHTTP(t *testing.T, handler http.Handler) runtimeclient.RemoteConfig {
	t.Helper()
	remote := httptest.NewServer(handler)
	t.Cleanup(remote.Close)
	return runtimeclient.RemoteConfig{Endpoint: remote.URL, Token: testRuntimeHTTPToken}
}

func connectRuntimeHTTP(t *testing.T, host *Instance, limit int, roots ...string) *runtimeclient.Client {
	t.Helper()
	return connectHTTPHandler(t, runtimeHTTPHandler(t, host, roots...), limit)
}

func connectHTTPHandler(t *testing.T, handler http.Handler, limit int) *runtimeclient.Client {
	t.Helper()
	cfg := serveRuntimeHTTP(t, handler)
	cfg.MaxMessageBytes = limit
	client, err := runtimeclient.Connect(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}

func steerRequest(t *testing.T, ctx context.Context, api *protocolFixture, key protocol.SessionKey, root string, input []protocol.InputBlock) protocol.SteerRunRequest {
	t.Helper()
	current, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: key, RunID: root})
	if err != nil || !current.Run.Actions.Steer.Allowed() {
		t.Fatalf("missing steer condition for %s: %+v, %v", root, current, err)
	}
	return protocol.SteerRunRequest{SessionKey: key, RootRunID: root, Condition: current.Run.Actions.Steer.Condition, Input: input}
}

// Stable labels let independent processes refer to the same original test command.
func fixtureCommandKey(label string) string {
	return identity.DigestStrings("runtime-test", label).String()
}
