package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPAuthorizationReadsTheOriginalConnector(t *testing.T) {
	remote := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	original := installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: "original-connector-auth", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
		HandshakeMS: 5000,
	}, "create-original-server")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	request := r.serverTarget(server)
	const key = "start-authorization-on-original"
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, request, key).(*protocol.MCPAuthorization)
	accepted := awaitMCPAuthorization(t, r, ref.ID)
	if accepted.State != protocol.MCPAuthorizationConnected {
		t.Fatalf("the original connector did not accept the result: %+v", accepted)
	}

	replacement := r.installAndInspect(filepath.Join(firstPartyPackages, "mcp"), "install-replacement-connector")
	if replacement.ID == original.ID {
		t.Fatal("replacement must have a separate private directory")
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(replacement.ID, true), "enable-replacement-connector")
	r.must(delivery.BindingsChoose, r.choose(mcpconnector.Reference, replacement.ID, mcpconnector.Export), "select-replacement-connector")

	replayed := r.must(delivery.MCPAuthorizationAttemptsCreate, request, key).(*protocol.MCPAuthorization)
	if *replayed != *ref {
		t.Fatalf("selection changed the accepted reference: %+v, want %+v", replayed, ref)
	}
	observed, err := r.authorization(t.Context(), ref.ID)
	if err != nil || !reflect.DeepEqual(observed, accepted) {
		t.Fatalf("selection changed the owned outcome: %+v, %v; want %+v", observed, err, accepted)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	observed, err = r.authorization(t.Context(), ref.ID)
	if err != nil || !reflect.DeepEqual(observed, accepted) {
		t.Fatalf("restart lost the original connector route: %+v, %v; want %+v", observed, err, accepted)
	}

	r.must(delivery.PluginsSetEnablement, r.enablement(original.ID, false), "disable-original-connector")
	if _, err := r.authorization(t.Context(), ref.ID); !errors.Is(err, protocol.ErrConnectorUnavailable) {
		t.Fatalf("revoked owner must report unavailability: %v", err)
	}
}

func awaitMCPAuthorization(t *testing.T, r *poMCPRuntime, id string) *protocol.MCPAuthorization {
	t.Helper()
	return awaitRuntimeState(t, t.Context(), r.api, protocol.Topic{Name: protocol.TopicMCP}, "authorization "+id, func(ctx context.Context) (*protocol.MCPAuthorization, error) {
		return r.authorization(ctx, id)
	}, func(attempt *protocol.MCPAuthorization) bool {
		return attempt.FinishedAt != nil
	})
}
