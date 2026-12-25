package bootstrap

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/managed"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

type noMaintenance struct{}

func (noMaintenance) Maintain(
	context.Context,
	identity.RunID,
) []error {
	return nil
}

func openProtocolRuntime(t *testing.T, model chat.Model) (*Instance, *protocolFixture, *persistence.Bundle) {
	t.Helper()
	stores := openProtocolStores(t)
	cfg := protocolRuntimeConfig(t, stores, model)
	host, api := buildProtocolRuntime(t, cfg, stores.DataDirectory)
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
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatalf("build chat client: %v; close: %v", err, stores.Close())
	}
	return protocolHostConfig(t, stores, testChatResolver(client), runner)
}

func protocolHostConfig(t *testing.T, stores *persistence.Bundle, providers modelProviderAdapters, runner *managed.Supervisor) assemblyConfig {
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
	cfg.maintenance = noMaintenance{}
	cfg.processRunner = runner
	return cfg
}

func buildProtocolRuntime(t *testing.T, cfg assemblyConfig, cwd string) (*Instance, *protocolFixture) {
	t.Helper()
	host := assembleTestRuntime(t, cfg)
	api, err := protocolHandler(host, cwd)
	if err != nil {
		t.Fatalf("build protocol server: %v; close: %v", err, host.Close())
	}
	startTestRuntime(t, host, api, cfg.stores)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Errorf("close protocol runtime: %v", err)
		}
	})
	return host, api
}

func startTestRuntime(t *testing.T, host *Instance, api *protocolFixture, stores *persistence.Bundle) {
	t.Helper()
	if err := startTestRuntimeWithReplayStore(t, host, api, stores, stores.Idempotency); err != nil {
		t.Fatalf("recover uncertain executions: %v; close: %v", err, host.Close())
	}
}

type commandReservationGate struct {
	operation.ReplayStore
	key      string
	reserved chan<- struct{}
	proceed  <-chan struct{}
}

func (g commandReservationGate) Claim(ctx context.Context, claim operation.ReplayClaim, owner operation.SettlementOwner, settlement []byte) (operation.ReplayRecord, bool, error) {
	record, claimed, err := g.ReplayStore.Claim(ctx, claim, owner, settlement)
	if err == nil && claimed && claim.Key == g.key {
		close(g.reserved)
		<-g.proceed
	}
	return record, claimed, err
}

func startTestRuntimeWithReplayStore(t *testing.T, host *Instance, api *protocolFixture, stores *persistence.Bundle, replayStore operation.ReplayStore) error {
	t.Helper()
	if err := host.bindEndpoint(api.handler, replayStore, stores.ValidateDirectory); err != nil {
		t.Fatalf("construct Runtime endpoint: %v; close: %v", err, host.Close())
	}
	if err := host.publishHostServices(); err != nil {
		t.Fatalf("publish host services: %v; close: %v", err, host.Close())
	}
	return host.application.recoverUncertainExecutions(t.Context())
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

func protocolHandler(host *Instance, cwd string) (*protocolFixture, error) {
	handler, err := host.application.newDeliveryHandler(protocol.ServerInfo{
		Build: "0.0.0-test", InstanceID: delivery.NewInstanceID(),
	})
	if err != nil {
		return nil, err
	}
	return &protocolFixture{handler: handler, host: host}, nil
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
	if _, _, err := api.subscribe[*protocol.WatchStart, protocol.SessionEvent](ctx, "sessions.watch", protocol.WatchSessionRequest{GetSessionSnapshotRequest: window, After: previous.Cursor}); !errors.Is(err, protocol.ErrCursorExpired) {
		t.Fatalf("subscription with a previous runtime position: want cursor_expired, got %v", err)
	}
	restored, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", window)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Cursor == "" || previous.Cursor == restored.Cursor {
		t.Fatal("restart reused the previous observation window")
	}
	previous.Cursor, restored.Cursor = "", ""
	if !reflect.DeepEqual(previous, *restored) {
		t.Fatalf("committed session changed across restart: before=%+v after=%+v", previous, *restored)
	}
}

func connectRuntimeHTTP(t *testing.T, host *Instance, api *protocolFixture, limit int, roots ...string) *runtimeclient.Client {
	t.Helper()
	discovery, err := api.query[*protocol.DiscoverResponse](t.Context(), "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	const token = "runtime-http-test-token"
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(), Addr: "127.0.0.1:0", ServerInfo: discovery.ServerInfo, LocalToken: token, WorkspaceRoots: roots,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	remote := httptest.NewServer(server.Handler())
	t.Cleanup(remote.Close)
	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{Endpoint: remote.URL, Token: token, MaxMessageBytes: limit})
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
	if err != nil || !current.Run.Actions.Steer.Allowed || current.Run.Actions.Steer.Condition == nil {
		t.Fatalf("missing steer condition for %s: %+v, %v", root, current, err)
	}
	return protocol.SteerRunRequest{SessionKey: key, RootRunID: root, Condition: current.Run.Actions.Steer.Condition.Token, Input: input}
}

// Stable labels let independent processes refer to the same original test command.
func fixtureCommandKey(label string) string {
	return identity.DigestStrings("runtime-test", label).String()
}
