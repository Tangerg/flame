package terminal

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalSaysWhyAnMCPServerProvidesNoTools(t *testing.T) {
	connection, session := openSessionNavigationRuntime(t)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	const name = "gone"
	if err := connection.CreateServer(t.Context(), mutation.NewCommandID(), protocol.MCPServerDraft{
		Name: name, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: gone.URL},
		HandshakeMS: 5000,
	}, mutation.Initial); err != nil {
		t.Fatal(err)
	}
	host := openSessionNavigationTerminal(t, connection, session)
	for command, shown := range map[string]string{
		"/mcp":               "it cannot be reached",
		"/mcp-tools":         name + " did not connect: it cannot be reached",
		"/mcp-tools " + name: "/mcp-reconnect " + name + " tries again",
	} {
		if !host.Type(command) || !host.Press(input.Enter) {
			t.Fatalf("terminal refused %q", command)
		}
		host.Shows(t, shown)
		if !host.Press(input.Esc) {
			t.Fatalf("terminal refused to close %q", command)
		}
		host.Shows(t, "Ask flame")
	}
}
