package terminal

import (
	"maps"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalMCPFormPreservesOnlyExplicitStringInputs(t *testing.T) {
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	connection, session := openSessionNavigationRuntime(t, program)
	host := openSessionNavigationTerminal(t, connection, session)
	press := func(key input.Code) {
		t.Helper()
		if !host.Press(key) {
			t.Fatalf("terminal refused key %v", key)
		}
	}
	typeText := func(text string) {
		t.Helper()
		if !host.Type(text) {
			t.Fatal("terminal refused form input")
		}
	}
	replaceText := func(text string) {
		t.Helper()
		if !host.Send(input.Key{Code: input.Character, Rune: 'a', Mods: input.Alt}) {
			t.Fatal("terminal refused to select the field's text")
		}
		typeText(text)
	}

	const name = "argument-evidence"
	typeText("/mcp-create")
	press(input.Enter)
	host.Shows(t, "Create MCP server · 1/3")
	typeText(name)
	press(input.Tab)
	press(input.Down)
	press(input.Tab)
	press(input.Tab)
	press(input.Down)
	press(input.Enter)
	host.Shows(t, "Create MCP server · 2/3")

	press(input.Down)
	press(input.Tab)
	typeText(`["", "  ", null]`)
	press(input.Enter)
	host.Shows(t, "must be a JSON string")
	replaceText(`["", "  "]`)
	press(input.Tab)
	press(input.Down)
	press(input.Tab)
	typeText(`{"EMPTY":null}`)
	press(input.Enter)
	host.Shows(t, "within \"/EMPTY\": must be a JSON string")
	replaceText(`{"EMPTY":"","SPACE":"  "}`)
	press(input.Enter)
	host.Shows(t, "Create MCP server · 3/3")
	press(input.Enter)
	host.Shows(t, "creating MCP server "+name+" complete")
	typeText("/mcp")
	press(input.Enter)
	host.Shows(t, name)
	readConfigured := func() protocol.MCPServer {
		t.Helper()
		servers, err := connection.Servers(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(servers, func(server protocol.MCPServer) bool {
			return server.Name == name && server.Origin == protocol.MCPOriginUser
		})
		if index < 0 {
			t.Fatalf("Runtime has no user server %q", name)
		}
		return servers[index]
	}
	created := readConfigured()
	empty, found := created.Connection.Env["EMPTY"]
	if created.State != protocol.MCPServerDisabled ||
		len(created.Connection.Args) != 0 || created.Connection.Executable == nil || !created.Connection.Executable.Enabled ||
		!found || !empty.Configured || !created.Connection.Env["SPACE"].Configured {
		t.Fatalf("configured server lost explicitly typed values: %+v", created)
	}

	press(input.Esc)
	host.Shows(t, "Ask flame")
	typeText("/mcp-edit " + name)
	press(input.Enter)
	host.Shows(t, "Configure MCP server · "+name+" · 1/2")
	press(input.Enter)
	host.Shows(t, "Configure MCP server · "+name+" · 2/2")
	const timeoutMS = 7351
	replaceText(strconv.Itoa(timeoutMS))
	press(input.Enter)
	host.Shows(t, "updating MCP server "+name+" complete")
	typeText("/mcp")
	press(input.Enter)
	host.Shows(t, "Handshake timeout (ms)  "+strconv.Itoa(timeoutMS))
	updated := readConfigured()
	if updated.Version == created.Version || updated.HandshakeMS != timeoutMS ||
		!slices.Equal(updated.Connection.Args, created.Connection.Args) || updated.Connection.Executable == nil || *updated.Connection.Executable != *created.Connection.Executable ||
		!maps.Equal(updated.Connection.Env, created.Connection.Env) {
		t.Fatalf("timeout edit changed the original connection or failed to commit: %+v", updated)
	}
}
