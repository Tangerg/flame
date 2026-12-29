package bootstrap

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	frame "github.com/Tangerg/frame/sdk/go"
)

// Nobody canceled the call, so the model has to learn why it got no result.
func TestRestartEndsACallThatKeepsItsPluginRunning(t *testing.T) {
	f := openCallingRuntime(t, approval.ModeYolo)
	entered := make(chan struct{})
	installation := f.installTool(testsupport.Must(pluginsdk.NewQueryTool(fixtureTool, func(ctx context.Context, _ valueInput) (string, error) {
		close(entered)
		<-ctx.Done()
		return "", ctx.Err()
	})), nil)
	run := f.start()
	waitForSignal(t, entered, "the installed tool")

	f.restartBackend(installation)
	if outcome := run.end(); outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run = %s", generatedJSON(t, outcome))
	}
	call := run.lastCall()
	if evidence := generatedJSON(t, call.Body).String(); call.State != protocol.ItemFailed || !strings.Contains(evidence, "cannot run right now: it was restarted during the call") {
		t.Fatalf("Tool call = %s %s", call.State, evidence)
	}
}

// A plugin ends with the plugin it needs. Nobody can use the Tools it stopped
// offering, so it has to return on its own.
func TestPluginOffersItsToolsAgainAfterThePluginItNeedsRestarted(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	defer r.close()
	starts := make(chan struct{}, 2)
	const contracts = "io.github.tangerg.flame/contracts/"
	catalog, serveCatalog := fixtureCapability(t, "example.catalog")
	reader, serveReader := fixtureCapability(t, "example.reader")
	install := func(name string, contribution map[string]any, needed *plugincontract.Capability, unit backend.Unit, started func()) string {
		t.Helper()
		address := listenTestBackend(t, func(ctx context.Context, connection net.Conn) {
			started()
			_ = backend.ServeChannel(ctx, connection, unit)
		})
		contribution["id"], contribution["contract"] = name, contracts+name+".json"
		files := testPackage(t, "example."+name, map[string]any{"backend": relayBackend(address), "contributions": []any{contribution}})
		files[contracts+name+".json"] = unit.Contributions[name].Identity().String()
		if needed != nil {
			files[contracts+"needed.json"] = needed.Identity().String()
		}
		source := poMCPPackage(t, files)
		authorPluginPackage(t, source)
		return r.activate(source, name).ID
	}
	provider := install("catalog", map[string]any{}, nil, backend.Unit{
		Contributions: map[string]*plugincontract.Capability{"catalog": catalog},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{"catalog": {serveCatalog}}}, nil
		},
	}, func() {})
	r.awaitBackend(provider, protocol.BackendRunning)
	consumer := install("reader", map[string]any{"requires": []any{map[string]any{"id": "catalog", "contract": contracts + "needed.json"}}}, catalog, backend.Unit{
		Contributions: map[string]*plugincontract.Capability{"reader": reader},
		Requirements:  map[string]*plugincontract.Capability{process.RequirementSlot("reader", "catalog"): catalog},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{"reader": {serveReader}},
				ToolSummary:   "Read the catalog.", Tools: []pluginsdk.Tool{valueTool("reader_read", func(value string) string { return value })},
			}, nil
		},
	}, func() { starts <- struct{}{} })
	waitForSignal(t, starts, "the first start of the plugin that needs the other one")
	r.awaitTools(consumer, onlyTool("reader_read"))

	r.restartBackend(provider)
	waitForSignal(t, starts, "its start after the restart")
	r.awaitTools(consumer, onlyTool("reader_read"))
}

func fixtureCapability(t *testing.T, reference string) (*plugincontract.Capability, frame.Implementation) {
	t.Helper()
	method := testsupport.Must(frame.NewTypedMethod[valueInput, string](frame.MethodConfig{
		Name: reference + "/read.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read a fixture value.",
	}))
	capability := testsupport.Must(plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: reference, Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, method.Method()))
	return capability, testsupport.Must(method.ImplementQuery(func(_ context.Context, input valueInput) (string, error) { return input.Value, nil }))
}
