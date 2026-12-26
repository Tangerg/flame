package bootstrap

import (
	"context"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestToolSwitchAndItsReceiptCommitTogether(t *testing.T) {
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
		Name: "switch.commit", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
		HandshakeMS: 5000,
	}
	server := host.createUserServer(candidate, "create-switched-server")
	candidate.Name = "switch_commit"
	other := host.createUserServer(candidate, "create-colliding-server")
	tool, sibling := host.awaitTool(server, toolName), host.awaitTool(other, toolName)
	if tool.Name == sibling.Name {
		t.Fatalf("two servers offer the model the same name %q", tool.Name)
	}

	expect := func(enabled bool) {
		t.Helper()
		current := host.toolsFrom(server)
		if len(current) != 1 || current[0].Identity != tool.Identity || current[0].Enabled != enabled {
			t.Fatalf("tool = %+v, want enabled %v", current, enabled)
		}
		if untouched := host.toolsFrom(other); len(untouched) != 1 || !untouched[0].Enabled || untouched[0].Identity != sibling.Identity {
			t.Fatalf("the switch of one tool changed another one: %+v", untouched)
		}
	}
	disable, enable := protocol.ToolSwitch{Tool: tool.Identity}, protocol.ToolSwitch{Tool: tool.Identity, Enabled: true}
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refused := host.Endpoint().Invoke(t.Context(), delivery.ToolsSetEnabled, disable, protocol.CommandOptions{IdempotencyKey: disableKey})
	allowReceipt()
	if refused.Failure == nil {
		t.Fatal("disabled the tool despite a refused receipt")
	}
	expect(true)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	written := make(chan protocol.Failure, 1)
	go func() {
		result := host.Endpoint().Invoke(ctx, delivery.ToolsSetEnabled, disable, protocol.CommandOptions{IdempotencyKey: disableKey})
		written <- result.Failure
	}()
	select {
	case <-committed:
	case failure := <-written:
		t.Fatalf("disable tool ended without reaching its commit: %v", failure)
	case <-ctx.Done():
		t.Fatal("the switch of the tool did not commit")
	}
	expect(false)
	close(release)
	if failure := <-written; failure != nil {
		t.Fatal(failure)
	}

	host.must(delivery.ToolsSetEnabled, enable, fixtureCommandKey("enable-tool"))
	host.must(delivery.ToolsSetEnabled, disable, disableKey)
	expect(true)

	reader := reviewedBuiltin(t, host.api, builtin.Read)
	replaced := tool.Identity
	replaced.Fingerprint = reader.Fingerprint
	host.mustFail(delivery.ToolsSetEnabled, protocol.ToolSwitch{Tool: replaced}, fixtureCommandKey("disable-replaced-source"), protocol.ErrSourceChanged)
	host.mustFail(delivery.ToolsSetEnabled, protocol.ToolSwitch{Tool: reader}, fixtureCommandKey("disable-builtin"), protocol.ErrInvalidParams)
	expect(true)
}
