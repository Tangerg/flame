package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

func disabledToolsSchema() string {
	return `CREATE TABLE IF NOT EXISTS disabled_tools (
 ` + toolColumns() + `,
 PRIMARY KEY (tool_kind, tool_source, tool_name),
 CHECK (tool_kind <> '` + string(tool.BuiltInKind) + `')
)`
}

// disabledToolStore holds the Tools of plugins and MCP servers that the user
// turned off. Every other Tool is on.
type disabledToolStore struct{ db *database }

func (d *disabledToolStore) List(ctx context.Context) (map[tool.Ref]bool, error) {
	return scopedValue(ctx, d.db.read, func(ctx context.Context) (map[tool.Ref]bool, error) {
		rows, err := d.db.connection(ctx).QueryContext(ctx, `SELECT tool_kind, tool_source, tool_name FROM disabled_tools`)
		if err != nil {
			return nil, fmt.Errorf("persistence: list disabled tools: %w", err)
		}
		defer rows.Close()
		disabled := make(map[tool.Ref]bool)
		for rows.Next() {
			var kind tool.SourceKind
			var source, name string
			if err := rows.Scan(&kind, &source, &name); err != nil {
				return nil, fmt.Errorf("persistence: scan disabled tool: %w", err)
			}
			ref, err := tool.Restore(kind, source, name)
			if err != nil {
				return nil, fmt.Errorf("persistence: decode disabled tool: %w", err)
			}
			disabled[ref] = true
		}
		return disabled, rows.Err()
	})
}

func (d *disabledToolStore) SetEnabled(ctx context.Context, ref tool.Ref, enabled bool) error {
	statement := `INSERT INTO disabled_tools (tool_kind, tool_source, tool_name) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`
	if enabled {
		statement = `DELETE FROM disabled_tools WHERE tool_kind = ? AND tool_source = ? AND tool_name = ?`
	}
	return d.db.write(ctx, func(ctx context.Context) error {
		if _, err := d.db.connection(ctx).ExecContext(ctx, statement, toolArgs(ref)...); err != nil {
			return fmt.Errorf("persistence: turn tool %s on or off: %w", ref, err)
		}
		return nil
	})
}
