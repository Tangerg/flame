package persistence

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

// toolColumns name a Tool as its source does. What a person decided about the
// Tool goes with the plugin or the server that offers it.
func toolColumns() string {
	return fmt.Sprintf(`tool_kind TEXT NOT NULL CHECK (%[1]s),
 tool_source TEXT NOT NULL CHECK ((tool_source = '') = (tool_kind = '%[2]s')),
 tool_name TEXT NOT NULL CHECK (tool_name <> ''),
 installation_id TEXT GENERATED ALWAYS AS (CASE WHEN tool_kind = '%[3]s' THEN tool_source END)
    VIRTUAL REFERENCES plugin_installations(id) ON DELETE CASCADE,
 mcp_server TEXT GENERATED ALWAYS AS (CASE WHEN tool_kind = '%[4]s' THEN tool_source END)
    VIRTUAL REFERENCES mcp_servers(name) ON DELETE CASCADE`,
		oneOf("tool_kind", tool.SourceKinds()...), tool.BuiltInKind, tool.PluginKind, tool.MCPKind)
}

func toolArgs(ref tool.Ref) []any {
	return []any{string(ref.Source().Kind()), ref.Source().Name(), ref.Name()}
}
