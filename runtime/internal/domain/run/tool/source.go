package tool

import (
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type SourceKind string

const (
	BuiltInKind SourceKind = "builtIn"
	PluginKind  SourceKind = "plugin"
	MCPKind     SourceKind = "mcp"
)

func SourceKinds() []SourceKind { return []SourceKind{BuiltInKind, PluginKind, MCPKind} }

// Source is what offers a Tool: Runtime itself, an installed plugin or an MCP
// server.
type Source struct {
	kind   SourceKind
	plugin identity.InstallationID
	server mcpserver.Name
}

func (s Source) Kind() SourceKind { return s.kind }

func (s Source) Plugin() (identity.InstallationID, bool) { return s.plugin, s.kind == PluginKind }

func (s Source) MCP() (mcpserver.Name, bool) { return s.server, s.kind == MCPKind }

// Name tells one plugin, or one server, from the others. Runtime has none.
func (s Source) Name() string {
	switch s.kind {
	case PluginKind:
		return s.plugin.String()
	case MCPKind:
		return s.server.String()
	default:
		return ""
	}
}
