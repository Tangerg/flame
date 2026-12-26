package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

const disabledToolsSchema = `CREATE TABLE IF NOT EXISTS disabled_tools (
	source_id INTEGER NOT NULL REFERENCES mcp_sources(id) ON DELETE CASCADE,
	tool_name TEXT NOT NULL CHECK (tool_name <> ''),
	PRIMARY KEY (source_id, tool_name)
)`

// disabledToolStore holds the Tools of plugins and MCP servers that the user
// turned off. Every other Tool is on.
type disabledToolStore struct{ db *database }

func (d *disabledToolStore) List(ctx context.Context) (map[tool.Ref]bool, error) {
	return scopedValue(ctx, d.db.read, func(ctx context.Context) (map[tool.Ref]bool, error) {
		rows, err := d.db.connection(ctx).QueryContext(ctx, `SELECT s.origin, s.installation_id, s.name, d.tool_name
		   FROM disabled_tools d JOIN mcp_sources s ON s.id = d.source_id`)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list disabled tools: %w", err)
		}
		defer rows.Close()
		disabled := make(map[tool.Ref]bool)
		for rows.Next() {
			var source storedMCPSource
			var name string
			if err := rows.Scan(&source.origin, &source.installation, &source.name, &name); err != nil {
				return nil, fmt.Errorf("sqlite: scan disabled tool: %w", err)
			}
			server, err := source.id()
			if err != nil {
				return nil, err
			}
			remote, err := mcpserver.ParseRemoteToolName(name)
			if err != nil {
				return nil, fmt.Errorf("sqlite: decode disabled tool: %w", err)
			}
			ref, err := tool.MCP(server, remote)
			if err != nil {
				return nil, err
			}
			disabled[ref] = true
		}
		return disabled, rows.Err()
	})
}

func (d *disabledToolStore) SetEnabled(ctx context.Context, ref tool.Ref, enabled bool) error {
	server, remote, ok := ref.MCP()
	if !ok {
		return fmt.Errorf("sqlite: tool %s is always on", ref)
	}
	statement := `INSERT INTO disabled_tools (source_id, tool_name) VALUES (` + mcpSourceIDQuery + `, ?) ON CONFLICT DO NOTHING`
	if enabled {
		statement = `DELETE FROM disabled_tools WHERE source_id = ` + mcpSourceIDQuery + ` AND tool_name = ?`
	}
	return d.db.write(ctx, func(ctx context.Context) error {
		if _, err := d.db.connection(ctx).ExecContext(ctx, statement, append(mcpSourceArgs(server), remote.String())...); err != nil {
			return fmt.Errorf("sqlite: turn tool %s on or off: %w", ref, err)
		}
		return nil
	})
}
