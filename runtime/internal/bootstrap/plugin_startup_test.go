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
			reviews := serveTestBackend(t, backend.Unit{Name: "reviews", Prepare: func(ctx context.Context, _ backend.Setup) (backend.Prepared, error) {
				if blockedPhase == "prepare" {
					return backend.Prepared{}, block(ctx)
				}
				return backend.Prepared{ToolSummary: "Record code reviews.", Tools: tools, Activate: block}, nil
			}})
			cfg := testRuntimeConfig(t)
			source := poMCPPackage(t, echoPackage(t, reviews, echoBackend(t, "healthy", "ping")))
			authorPluginPackage(t, source)
			first := poMCPOpen(t, cfg)
			installed := poMCPActivate(first, source)
			if len(installed.Details.Servers) != 2 {
				t.Fatalf("fixture backend was not admitted: %+v", installed.Selected)
			}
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
			api, err := pluginProtocolHandler(host, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := host.bindEndpoint(api.handler, cfg.stores.Idempotency, cfg.stores.ValidateDirectory); err != nil {
				t.Fatal(err)
			}
			restarted := &poMCPRuntime{t: t, Instance: host, api: api}
			waitStartupSignal(t, entered, "restarted blocked connection")
			page := restarted.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation])
			if len(page.Data) != 1 || page.Data[0].ID != installed.ID {
				t.Fatalf("plugin management became unavailable: %+v", page.Data)
			}
			restarted.poMCPTools(new(installedServerKey(installed.ID, "healthy")), func(tools []protocol.MCPTool) bool { return len(tools) == 1 })
			cancel()
			restarted.must(delivery.PluginsSetEnablement, restarted.enablement(installed.ID, false), fixtureCommandKey("disable"))
			waitStartupSignal(t, settled, "disabled connection retirement")
			remaining := restarted.must(delivery.MCPToolsList, protocol.ListMCPToolsRequest{}, "").(*protocol.Page[protocol.MCPTool])
			if len(remaining.Data) != 0 {
				t.Fatal("blocked source published executable tools")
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
