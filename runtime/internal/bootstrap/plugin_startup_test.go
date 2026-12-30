package bootstrap

import (
	"context"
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
			waitStartupSignal(t, entered, "initial blocked connection")
			first.close()
			reopenTestStores(t, &cfg)
			waitStartupSignal(t, settled, "initial connection retirement")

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
			waitStartupSignal(t, entered, "restarted blocked connection")
			page := restarted.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation])
			if len(page.Data) != 2 {
				t.Fatalf("plugin management became unavailable: %+v", page.Data)
			}
			restarted.awaitTools(healthy, onlyTool("ping"))
			restarted.must(delivery.BackendsRestart, protocol.RestartBackendRequest{InstallationID: blocked}, fixtureCommandKey("restart"))
			waitStartupSignal(t, settled, "replaced connection retirement")
			waitStartupSignal(t, entered, "replacement connection")
			restarted.awaitBackend(blocked, protocol.BackendStarting)
			cancel()
			restarted.must(delivery.PluginsSetEnablement, restarted.enablement(blocked, false), fixtureCommandKey("disable"))
			waitStartupSignal(t, settled, "disabled connection retirement")
			if offered := restarted.toolsFrom(blocked); len(offered) != 0 {
				t.Fatalf("a disabled plugin offers tools: %+v", offered)
			}
			if offered := restarted.toolsFrom(healthy); !onlyTool("ping")(offered) {
				t.Fatalf("disabling one plugin changed the tools of another: %+v", offered)
			}
		})
	}
}

func waitStartupSignal(t *testing.T, signal <-chan struct{}, phase string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatalf("%s did not settle", phase)
	}
}
