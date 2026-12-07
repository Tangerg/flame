package bootstrap

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framehost "github.com/Tangerg/frame/sdk/go/host"
	"github.com/Tangerg/frame/sdk/go/managed"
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

func openProtocolRuntime(t *testing.T, model chat.Model) (*Instance, *delivery.Handler) {
	t.Helper()
	dataDirectory := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: dataDirectory, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatalf("open persistence: %v", err)
	}
	cfg := protocolRuntimeConfig(t, stores, model)
	return buildProtocolRuntime(t, cfg, stores.DataDirectory)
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
		_ = stores.Close()
		t.Fatalf("build chat client: %v", err)
	}
	cfg := composeConfig(
		config.Settings{DefaultSelection: testsupport.MustModelSelection("anthropic", "claude-test")},
		stores,
		"sha256:0000000000000000000000000000000000000000000000000000000000000000",
		testsupport.CurrentDistribution(t),
		testDistributionPreset(t),
	)
	cfg.modelProviders = testChatResolver(client)
	cfg.userHome = stores.DataDirectory
	cfg.defaultWorkspacePath = stores.DataDirectory
	cfg.maintenance = noMaintenance{}
	cfg.processRunner = runner
	return cfg
}

func buildProtocolRuntime(t *testing.T, cfg assemblyConfig, cwd string) (*Instance, *delivery.Handler) {
	t.Helper()
	host := assembleTestRuntime(t, cfg)
	api, err := protocolHandler(host, cwd)
	if err != nil {
		_ = host.Close()
		t.Fatalf("build protocol server: %v", err)
	}
	startTestRuntime(t, host, api, cfg.stores)
	return host, api
}

func startTestRuntime(t *testing.T, host *Instance, api *delivery.Handler, stores *persistence.Bundle) {
	t.Helper()
	if err := startTestRuntimeWithReplayStore(t, host, api, stores, stores.Idempotency); err != nil {
		t.Fatalf("recover uncertain executions: %v; close: %v", err, host.Close())
	}
}

func startTestRuntimeWithReplayStore(t *testing.T, host *Instance, api *delivery.Handler, stores *persistence.Bundle, replayStore operation.ReplayStore) error {
	t.Helper()
	if err := host.bindEndpoint(api, replayStore, stores.ValidateDirectory); err != nil {
		t.Fatalf("construct Runtime endpoint: %v; close: %v", err, host.Close())
	}
	if err := host.publishCallbacks(); err != nil {
		t.Fatalf("publish Runtime callbacks: %v; close: %v", err, host.Close())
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
		_ = host.Close()
		t.Fatalf("recover runtime: %v", recoverStartupErr)
	}
	return host, framework
}

func protocolHandler(host *Instance, cwd string) (*delivery.Handler, error) {
	return host.application.newDeliveryHandler(protocol.ServerInfo{
		Name: "conformance-test", Version: "0.0.0-test", InstanceID: testsupport.RuntimeInstanceID,
		DefaultWorkspace: protocol.WorkspaceRef{Path: cwd}, Home: cwd,
	})
}

func callSessionImport(ctx context.Context, endpoint *delivery.Endpoint, artifact protocol.SessionArtifact) (*protocol.ImportSessionResponse, error) {
	return endpoint.Call[protocol.ImportSessionRequest, *protocol.ImportSessionResponse](
		ctx, delivery.SessionsImport, protocol.ImportSessionRequest{Artifact: artifact}, protocol.CallMetadata{},
	)
}

func waitForSignal(t *testing.T, signal <-chan struct{}, phase string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatalf("timed out waiting for %s", phase)
	}
}
