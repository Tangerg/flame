package bootstrap

import (
	"context"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPToolExposureAndItsReceiptCommitTogether(t *testing.T) {
	const setExposure = delivery.MCPToolsSetExposure
	const toolName = "record"
	const disableKey = "test-command-disable-original-tool"
	remote := poMCPRemote(t, toolName)
	cfg := testRuntimeConfig(t)
	instance := assembleTestRuntime(t, cfg)
	host := &poMCPRuntime{t: t, Instance: instance}
	t.Cleanup(host.close)
	api, err := pluginProtocolHandler(instance, cfg)
	if err != nil {
		t.Fatal(err)
	}
	committed, release := make(chan struct{}), make(chan struct{})
	commandID := operation.Identity(operation.Bind(t.Context(), cfg.stores.Idempotency.StoreIdentity().Scope(t.Context()), disableKey))
	if err := startTestRuntimeWithReplayStore(t, instance, api, cfg.stores, pausedReceiptCommit{cfg.stores.Idempotency, commandID, committed, release}); err != nil {
		t.Fatal(err)
	}
	host.api = api
	installExternalConnector(host)
	candidate := protocol.MCPServerDraft{
		Name: "exposure.commit", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
		HandshakeMS: 5000,
	}
	serverID := host.createUserServer(candidate, "create-exposure-server")
	candidate.Name = "exposure_commit"
	other := host.createUserServer(candidate, "create-colliding-server")
	host.poMCPTools(&other, func(tools []protocol.MCPTool) bool {
		return len(tools) == 1 && len(tools[0].Conflicts) == 1
	})

	serverTool := host.poMCPTools(&serverID, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == toolName })[0]
	exposure := func(enabled bool) protocol.MCPExposure {
		t.Helper()
		result, err := host.api.query[*protocol.Page[protocol.MCPExposure]](t.Context(), "mcp.exposure", protocol.ListMCPExposureRequest{ServerID: serverID})
		if err != nil || result == nil || len(result.Data) != 1 || result.Data[0].ServerID != serverID || result.Data[0].ToolID != serverTool.ID || result.Data[0].Enabled != enabled || result.Data[0].Effective() != enabled {
			t.Fatalf("tool exposure = %+v, %v, want enabled %v", result, err, enabled)
		}
		return result.Data[0]
	}
	disable := protocol.SetMCPToolExposureRequest{ServerID: serverID, ToolID: serverTool.ID, Version: serverTool.Exposure.Version, Enabled: false}
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refused := host.Endpoint().Invoke(t.Context(), setExposure, disable, protocol.CommandOptions{IdempotencyKey: disableKey})
	allowReceipt()
	if refused.Failure == nil {
		t.Fatal("disabled the tool despite a refused receipt")
	}
	exposure(true)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	written := make(chan protocol.Failure, 1)
	go func() {
		result := host.Endpoint().Invoke(ctx, setExposure, disable, protocol.CommandOptions{IdempotencyKey: disableKey})
		written <- result.Failure
	}()
	select {
	case <-committed:
	case failure := <-written:
		t.Fatalf("disable tool ended without reaching its commit: %v", failure)
	case <-ctx.Done():
		t.Fatal("tool exposure did not commit")
	}
	changed := exposure(false)
	tools := host.must(delivery.MCPToolsList, protocol.ListMCPToolsRequest{ServerID: other}, "").(*protocol.Page[protocol.MCPTool])
	close(release)
	if failure := <-written; failure != nil {
		t.Fatal(failure)
	}
	if len(tools.Data) != 1 || len(tools.Data[0].Conflicts) != 0 {
		t.Fatalf("tool catalog after committing exposure = %+v, want one enabled tool without a conflict", tools.Data)
	}

	host.mustFail(setExposure, disable, fixtureCommandKey("stale-disable"), protocol.ErrSourceChanged)
	host.must(setExposure, protocol.SetMCPToolExposureRequest{ServerID: serverID, ToolID: serverTool.ID, Version: changed.Version, Enabled: true}, fixtureCommandKey("enable-tool"))
	host.must(setExposure, disable, disableKey)
	exposure(true)
}
