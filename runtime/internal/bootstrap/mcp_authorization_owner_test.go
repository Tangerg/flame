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
	server := r.createUserServer(protocol.MCPServerCandidate{
		Name: "original-connector-auth", Enabled: true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: remote},
		HandshakeSeconds: 0,
	}, "create-original-server")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	request := protocol.CreateMCPAuthorizationAttemptRequest{Server: server}
	const key = "start-authorization-on-original"
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, request, key).(*protocol.MCPAuthorizationAttemptRef)
	accepted := awaitMCPAuthorization(t, r, ref.AttemptID)
	if accepted.Status.Type != protocol.MCPAuthorizationAttemptSucceeded {
		t.Fatalf("the original connector did not accept the result: %+v", accepted)
	}

	replacement := r.installAndInspect(filepath.Join(firstPartyPackages, "mcp"), "install-replacement-connector")
	if replacement.ID == original.ID {
		t.Fatal("replacement must have a separate private directory")
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: replacement.ID, Enabled: true}, "enable-replacement-connector")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{
		Role: mcpconnector.Reference, InstallationID: replacement.ID, Contribution: mcpconnector.Export,
	}, "select-replacement-connector")

	replayed := r.must(delivery.MCPAuthorizationAttemptsCreate, request, key).(*protocol.MCPAuthorizationAttemptRef)
	if *replayed != *ref {
		t.Fatalf("selection changed the accepted reference: %+v, want %+v", replayed, ref)
	}
	observed, err := r.api.GetMCPAuthorizationAttempt(t.Context(), ref.AttemptID)
	if err != nil || !reflect.DeepEqual(observed, accepted) {
		t.Fatalf("selection changed the owned outcome: %+v, %v; want %+v", observed, err, accepted)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	observed, err = r.api.GetMCPAuthorizationAttempt(t.Context(), ref.AttemptID)
	if err != nil || !reflect.DeepEqual(observed, accepted) {
		t.Fatalf("restart lost the original connector route: %+v, %v; want %+v", observed, err, accepted)
	}

	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: original.ID, Enabled: false}, "disable-original-connector")
	if _, err := r.api.GetMCPAuthorizationAttempt(t.Context(), ref.AttemptID); !errors.Is(err, protocol.ErrPluginUnavailable) {
		t.Fatalf("revoked owner must report unavailability: %v", err)
	}
}

func awaitMCPAuthorization(t *testing.T, r *poMCPRuntime, id string) *protocol.MCPAuthorizationAttempt {
	t.Helper()
	return awaitRuntimeState(t, t.Context(), r.api, protocol.TopicMCPChanged, "authorization "+id, func(ctx context.Context) (*protocol.MCPAuthorizationAttempt, error) {
		return r.api.GetMCPAuthorizationAttempt(ctx, id)
	}, func(attempt *protocol.MCPAuthorizationAttempt) bool {
		return attempt.Status.Type != protocol.MCPAuthorizationAttemptPending
	})
}
