package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestEnabledPluginCannotBlockRuntimeManagementAfterRestart(t *testing.T) {
	for _, blockedPhase := range []string{"prepare", "activate"} {
		t.Run(blockedPhase, func(t *testing.T) {
			entered := make(chan struct{}, 4)
			settled := make(chan struct{}, 4)
			block := func(ctx context.Context) error {
				entered <- struct{}{}
				<-ctx.Done()
				settled <- struct{}{}
				return context.Cause(ctx)
			}
			tools := []pluginsdk.Tool{valueTool("record", func(value string) string { return value })}
			reviews := serveTestBackend(t, backend.Unit{Prepare: func(ctx context.Context, _ backend.Setup) (backend.Prepared, error) {
				if blockedPhase == "prepare" {
					return backend.Prepared{}, block(ctx)
				}
				return backend.Prepared{ToolSummary: "Record code reviews.", Tools: tools, Activate: block}, nil
			}})
			cfg := testRuntimeConfig(t)
			first := poMCPOpen(t, cfg)
			activate := func(name string, served fixtureBackend) string {
				source := poMCPPackage(t, testPackage(t, name, map[string]any{"backend": served}))
				authorPluginPackage(t, source)
				return first.activate(source, name).ID
			}
			blocked, healthy := activate("blocked", reviews), activate("healthy", echoBackend(t, "ping"))
			waitForSignal(t, entered, "initial blocked connection")
			first.close()
			reopenTestStores(t, &cfg)
			waitForSignal(t, settled, "initial connection retirement")

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			host, err := assemble(ctx, cfg, newRuntimeLifetime(t.Context(), cfg.resources), buildToolEnvironment)
			if err != nil {
				t.Fatalf("enabled optional plugin blocked Runtime construction: %v", err)
			}
			defer func() {
				if err := host.Close(); err != nil {
					t.Error(err)
				}
			}()
			api := bindTestEndpoint(t, host)
			restarted := &poMCPRuntime{t: t, Instance: host, api: api}
			waitForSignal(t, entered, "restarted blocked connection")
			page := restarted.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation])
			if len(page.Data) != 2 {
				t.Fatalf("plugin management became unavailable: %+v", page.Data)
			}
			restarted.awaitTools(healthy, onlyTool("ping"))
			restarted.must(delivery.BackendsRestart, protocol.RestartBackendRequest{InstallationID: blocked}, fixtureCommandKey("restart"))
			waitForSignal(t, settled, "replaced connection retirement")
			waitForSignal(t, entered, "replacement connection")
			restarted.awaitBackend(blocked, protocol.BackendStarting)
			cancel()
			restarted.must(delivery.PluginsSetEnablement, restarted.enablement(blocked, false), fixtureCommandKey("disable"))
			waitForSignal(t, settled, "disabled connection retirement")
			if offered := restarted.toolsFrom(blocked); len(offered) != 0 {
				t.Fatalf("a disabled plugin offers tools: %+v", offered)
			}
			if offered := restarted.toolsFrom(healthy); !onlyTool("ping")(offered) {
				t.Fatalf("disabling one plugin changed the tools of another: %+v", offered)
			}
		})
	}
}

func TestShutdownDuringBackendResourceAcquisition(t *testing.T) {
	for _, want := range []error{context.Canceled, os.ErrNotExist} {
		t.Run(want.Error(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "pending")
			acquired := make(chan struct{})
			result := make(chan error, 1)
			served := serveTestBackend(t, backend.Unit{Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
				if err := os.Mkdir(path, 0o700); err != nil {
					return backend.Prepared{}, err
				}
				close(acquired)
				<-setup.Lifetime.Context().Done()
				err := setup.Cleanup("pending directory", func() error { return os.Remove(path) })
				result <- err
				return backend.Prepared{}, err
			}})
			host := poMCPOpen(t, testRuntimeConfig(t))
			source := poMCPPackage(t, testPackage(t, "pending-resource", map[string]any{"backend": served}))
			authorPluginPackage(t, source)
			host.activate(source, "pending-resource")
			waitForSignal(t, acquired, "backend resource acquisition")
			if want == os.ErrNotExist {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			host.close()
			select {
			case err := <-result:
				if want == os.ErrNotExist && errors.Is(err, context.Canceled) {
					t.Fatalf("shutdown concealed a release error: %v", err)
				}
				if !errors.Is(err, want) {
					t.Fatalf("cleanup during shutdown returned %v, want %v", err, want)
				}
			case <-time.After(lifecycleWaitBudget(t)):
				t.Fatal("backend did not finish releasing the pending resource")
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("pending resource survived shutdown: %v", err)
			}
		})
	}
}
