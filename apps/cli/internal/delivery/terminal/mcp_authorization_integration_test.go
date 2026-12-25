package terminal

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalRecoversTheOriginalMCPAuthorization(t *testing.T) {
	connection, session := openSessionNavigationRuntime(t)
	remote := httptest.NewServer(http.HandlerFunc(serveAuthorizationFixture))
	t.Cleanup(remote.Close)
	const name = "authorization-evidence"
	candidate := protocol.MCPServerDraft{
		Name: name, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL},
		HandshakeMS: 5000,
	}
	if err := connection.CreateServer(t.Context(), mutation.NewCommandID(), candidate, mutation.Initial); err != nil {
		t.Fatal(err)
	}

	servers, err := connection.Servers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	configured, err := mcp.Resolve(servers, name)
	if err != nil {
		t.Fatal(err)
	}
	server := configured.ID
	references := make(chan mcp.AuthorizationReference, 2)
	service := &lostMCPAuthorizationReply{Connection: connection, references: references}
	config := sessionNavigationConfig(service, session)
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")
	command := func(text string) {
		t.Helper()
		if !host.Type(text) || !host.Press(input.Enter) {
			t.Fatalf("terminal refused %q", text)
		}
	}
	command("/mcp")
	host.Shows(t, "MCP servers")
	host.Shows(t, name)
	host.Until(t, name+" to connect", func() bool {
		servers, err := connection.Servers(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(servers, func(entry protocol.MCPServer) bool {
			return entry.ID == server && entry.State == protocol.MCPServerReady
		})
	})
	if !host.Send(input.Key{Code: input.Character, Rune: 'f', Mods: input.Ctrl}) {
		t.Fatal("terminal refused to search the MCP directory")
	}
	host.Shows(t, "Find in the reader")
	candidate.Name, candidate.Enabled = "a-refresh", false
	if err := connection.CreateServer(t.Context(), mutation.NewCommandID(), candidate, mutation.Initial); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, candidate.Name)
	host.Shows(t, "Find in the reader")
	if !host.Press(input.Esc) {
		t.Fatal("terminal refused to close the directory search")
	}
	host.Hides(t, "Find in the reader")
	if !host.Press(input.Esc) {
		t.Fatal("terminal refused to close the MCP directory")
	}
	host.Shows(t, "Ask flame")
	start := "/" + mcpAuthorizationCommand + " " + name
	command(start)
	host.Shows(t, "the sign-in to "+name+" is not confirmed")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	readReference := func() mcp.AuthorizationReference {
		t.Helper()
		select {
		case reference := <-references:
			return reference
		case <-ctx.Done():
			t.Fatal("Runtime did not acknowledge the authorization", context.Cause(ctx))
			return mcp.AuthorizationReference{}
		}
	}
	initial := readReference()
	command(start)
	recovered := readReference()
	if recovered != initial {
		t.Fatalf("retry created authorization %q after Runtime accepted %q", recovered.ID, initial.ID)
	}
	host.Shows(t, "connected")
	attempt, err := connection.GetAuthorization(ctx, initial)
	if err != nil || attempt.Attempt.State != protocol.MCPAuthorizationConnected {
		t.Fatalf("Runtime authorization %q did not settle: %+v, %v", initial.ID, attempt, err)
	}
	if !host.Press(input.Esc) {
		t.Fatal("terminal refused to close the recovered authorization")
	}
	host.Shows(t, "Ask flame")
	command(start)
	next := readReference()
	if next == initial || next.Server != server {
		t.Fatalf("settled command did not release the server for a new authorization: %+v", next)
	}
	host.Shows(t, "connected")
}

type lostMCPAuthorizationReply struct {
	*runtimebinding.Connection
	references chan<- mcp.AuthorizationReference
	injected   atomic.Bool
}

func (l *lostMCPAuthorizationReply) StartAuthorization(ctx context.Context, commandID authoring.CommandID, server protocol.MCPServerTarget, mode mutation.Delivery) (mcp.AuthorizationReference, error) {
	reference, err := l.Connection.StartAuthorization(ctx, commandID, server, mode)
	if err != nil {
		return reference, err
	}
	select {
	case l.references <- reference:
	case <-ctx.Done():
		return mcp.AuthorizationReference{}, context.Cause(ctx)
	}
	if l.injected.CompareAndSwap(false, true) {
		return mcp.AuthorizationReference{}, fmt.Errorf("lost authorization acknowledgement: %w", conversation.ErrDisconnected)
	}
	return reference, nil
}

func serveAuthorizationFixture(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var message struct {
		ID     jsontext.Value `json:"id"`
		Method string         `json:"method"`
		Params struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"params"`
	}
	if err := json.UnmarshalRead(r.Body, &message); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if message.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var result jsontext.Value
	switch message.Method {
	case "initialize":
		result = jsontext.Value(fmt.Appendf(nil, `{"protocolVersion":%q,"capabilities":{"tools":{}},"serverInfo":{"name":"authorization-fixture","version":"1"}}`, message.Params.ProtocolVersion))
	case "tools/list":
		result = jsontext.Value(`{"tools":[]}`)
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, message.ID, result)
}
