package terminal

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalRecoversTheOriginalMCPAuthorization(t *testing.T) {
	var offline atomic.Bool
	var starts atomic.Int32
	connection, session := terminalWithFault(t, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		method := req.Header.Get("X-Method")
		if method == "mcp.authorize" {
			starts.Add(1)
		}
		if offline.Load() && (method == "mcp.authorize" || method == "commands.get") {
			loseReply(t, next, req)
		}
		next.ServeHTTP(w, req)
	})
	// Keep the first attempt in the server directory while the lost
	// command is recovered. Its reply and its sign-in finish independently.
	release := make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	defer resume()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if starts.Load() == 1 {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		serveAuthorizationFixture(w, r)
	}))
	t.Cleanup(remote.Close)
	const name = "authorization-evidence"
	candidate := protocol.MCPServerDraft{
		Name: name, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL},
		HandshakeMS: 5000,
	}
	if err := connection.CreateServer(t.Context(), candidate); err != nil {
		t.Fatal(err)
	}

	host := openSessionNavigationTerminal(t, connection, session)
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
			return entry.Name == name && entry.State == protocol.MCPServerReady
		})
	})
	if !host.Send(input.Key{Code: input.Character, Rune: 'f', Mods: input.Ctrl}) {
		t.Fatal("terminal refused to search the MCP directory")
	}
	host.Shows(t, "Find in the reader")
	candidate.Name, candidate.Enabled = "a-refresh", false
	if err := connection.CreateServer(t.Context(), candidate); err != nil {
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
	offline.Store(true)
	command(start)
	host.Shows(t, "could not confirm the request to start the sign-in to "+name)
	offline.Store(false)
	command(start)
	host.Shows(t, "status   pending")
	resume()
	host.Shows(t, "status   connected")
	if starts.Load() != 1 {
		t.Fatalf("the repeated sign-in started %d authorizations instead of finding the first", starts.Load())
	}
	if !host.Press(input.Esc) {
		t.Fatal("terminal refused to close the recovered authorization")
	}
	host.Shows(t, "Ask flame")
	command(start)
	host.Shows(t, "status   connected")
	if starts.Load() != 2 {
		t.Fatalf("a settled sign-in kept the server from a new one: %d authorizations", starts.Load())
	}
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
