package bootstrap

import (
	"database/sql/driver"
	json "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/protocol"
	modernsqlite "modernc.org/sqlite"
)

const (
	selectionAckHome     = "FLAME_TEST_SELECTION_ACK_HOME"
	selectionAckRunner   = "FLAME_TEST_SELECTION_ACK_RUNNER"
	selectionAckKey      = "choose-original-command"
	selectionAckPayload  = "selection-acknowledgement.json"
	selectionAckPrevious = "previous-connector.id"
)

func TestMCPConnectorSelectionAcknowledgementChild(t *testing.T) {
	home := os.Getenv(selectionAckHome)
	if home == "" {
		return
	}
	if err := modernsqlite.RegisterScalarFunction("test_connector_selection_ack_crash", 1,
		func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			body, ok := args[0].([]byte)
			if !ok {
				return nil, fmt.Errorf("expected a serialized acknowledgement, got %T", args[0])
			}
			if err := os.WriteFile(filepath.Join(home, selectionAckPayload), body, 0600); err != nil {
				return nil, err
			}
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	r := poMCPOpen(t, testRuntimeConfigAt(t, home, os.Getenv(selectionAckRunner)))
	original := installExternalConnector(r)
	if err := os.WriteFile(filepath.Join(home, selectionAckPrevious), []byte(original.ID), 0600); err != nil {
		t.Fatal(err)
	}
	replacement := enableReplacementConnector(r)

	questionCrashDatabase(t, home, `CREATE TRIGGER crash_before_connector_selection_acknowledgement
		BEFORE UPDATE OF payload ON idempotency_records
		WHEN OLD.key = '`+selectionAckKey+`' AND NEW.payload IS NOT NULL
		BEGIN SELECT test_connector_selection_ack_crash(NEW.payload); END`)
	request := r.choose(mcpconnector.Reference, replacement.ID, mcpconnector.Export)
	result := r.Endpoint().Invoke(t.Context(), delivery.BindingsChoose, request, protocol.CommandOptions{
		IdempotencyKey: selectionAckKey})
	t.Fatalf("selection did not stop before acknowledgement: %v", result.Failure)
}

func TestMCPConnectorSelectionAndAcknowledgementCommitTogether(t *testing.T) {
	home, runnerDir := disttest.TempDirectory(t), disttest.TempDirectory(t)
	testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)
	requireCrash(t, "TestMCPConnectorSelectionAcknowledgementChild", selectionAckHome+"="+home, selectionAckRunner+"="+runnerDir)
	questionCrashDatabase(t, home, "DROP TRIGGER crash_before_connector_selection_acknowledgement")
	payload, err := os.ReadFile(filepath.Join(home, selectionAckPayload))
	if err != nil {
		t.Fatal(err)
	}
	previous, err := os.ReadFile(filepath.Join(home, selectionAckPrevious))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Value protocol.Role `json:"value"`
	}
	if err := json.Unmarshal(payload, &captured, json.RejectUnknownMembers(true)); err != nil || captured.Value.Role != mcpconnector.Reference {
		t.Fatalf("unexpected candidate receipt: %+v, %v", captured.Value, err)
	}
	r := poMCPOpen(t, testRuntimeConfigAt(t, home, runnerDir))
	selection := r.role(mcpconnector.Reference)
	if selection.Selected == nil || selection.Selected.InstallationID != string(previous) {
		t.Fatalf("a choice escaped its acknowledgement transaction: %+v; previous=%s", selection, previous)
	}
	request := protocol.ChooseRoleRequest{Role: captured.Value.Role, Version: selection.Version, Selected: captured.Value.Selected}
	replayed := r.must(delivery.BindingsChoose, request, selectionAckKey).(*protocol.Role)
	if !reflect.DeepEqual(*replayed, captured.Value) {
		t.Fatalf("replayed selection = %+v, want %+v", replayed, captured.Value)
	}
}

func TestMCPConnectorKeepsItsConnectionsUntilAChoiceCommits(t *testing.T) {
	remote := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	original := installExternalConnector(r)
	replacement := enableReplacementConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: "selection-receipt-server", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
		HandshakeMS: 5000,
	}, "create-selection-receipt-server")
	ready := func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" }
	r.poMCPTools(&server, ready)
	requireVisible := func() {
		t.Helper()
		tools := r.must(delivery.MCPToolsList, protocol.ListMCPToolsRequest{ServerID: server}, "").(*protocol.Page[protocol.MCPTool])
		if !ready(tools.Data) {
			t.Fatalf("original connector tools = %+v", tools.Data)
		}
	}

	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	request := r.choose(mcpconnector.Reference, replacement.ID, mcpconnector.Export)
	failed := r.Endpoint().Invoke(t.Context(), delivery.BindingsChoose, request, protocol.CommandOptions{
		IdempotencyKey: "refused-connector-selection"})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("connector selection succeeded without its receipt")
	}
	selection := r.role(mcpconnector.Reference)
	if selection.Selected == nil || selection.Selected.InstallationID != original.ID {
		t.Fatalf("refused receipt changed the connector owner: %+v", selection)
	}
	requireVisible()

	questionCrashDatabase(t, cfg.stores.DataDirectory, `CREATE TRIGGER refuse_duplicate_connector_selection
		BEFORE UPDATE OF selected ON plugin_provider_selections
		WHEN NEW.selected=OLD.selected
		BEGIN SELECT RAISE(ABORT, 'the choice was already recorded'); END`)
	request = r.choose(mcpconnector.Reference, original.ID, mcpconnector.Export)
	r.must(delivery.BindingsChoose, request, "confirm-original-connector-selection")
	requireVisible()
}

func enableReplacementConnector(r *poMCPRuntime) *installedFixture {
	r.t.Helper()
	replacement := r.installAndInspect(filepath.Join(firstPartyPackages, "mcp"), fixtureCommandKey("install-replacement"))
	r.must(delivery.PluginsSetEnablement, r.enablement(replacement.ID, true), fixtureCommandKey("enable-replacement"))
	return r.pluginInstallation(replacement.ID)
}
