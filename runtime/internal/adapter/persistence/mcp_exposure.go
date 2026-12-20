package persistence

import (
	"context"
	"fmt"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

func (m *MCPServerStore) ListExposure(ctx context.Context) (tool.ExposurePolicy, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) (tool.ExposurePolicy, error) {
		rows, err := m.db.connection(ctx).QueryContext(ctx, `SELECT s.origin, s.installation_id, s.name, e.tool_name,e.revision,e.enabled
		   FROM mcp_tool_exposure e JOIN mcp_sources s ON s.id = e.source_id
		  ORDER BY s.origin <> 'user', s.installation_id, s.name, e.tool_name,e.revision,e.enabled`)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list mcp tool exposure: %w", err)
		}
		defer rows.Close()
		out := make(tool.ExposurePolicy)
		for rows.Next() {
			var source storedMCPSource
			var name string
			var choice tool.ExposureChoice
			if err := rows.Scan(&source.origin, &source.installation, &source.name, &name, &choice.Revision, &choice.Enabled); err != nil {
				return nil, fmt.Errorf("sqlite: scan mcp tool exposure: %w", err)
			}
			server, err := source.id()
			if err != nil {
				return nil, err
			}
			remote, err := mcpserver.ParseRemoteToolName(name)
			if err != nil {
				return nil, fmt.Errorf("sqlite: decode mcp tool exposure: %w", err)
			}
			ref, err := tool.MCP(server, remote)
			if err != nil {
				return nil, err
			}
			out[ref] = choice
		}
		return out, rows.Err()
	})
}

func (m *MCPServerStore) SetToolExposure(ctx context.Context, ref tool.Ref, previous string, choice tool.ExposureChoice) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		server, remote, ok := ref.MCP()
		if !ok {
			return fmt.Errorf("sqlite: exposure requires an MCP reference")
		}
		statement := `INSERT INTO mcp_tool_exposure (revision,enabled,source_id,tool_name) VALUES (?,?,` + mcpSourceIDQuery + `,?) ON CONFLICT DO NOTHING`
		args := append([]any{choice.Revision, choice.Enabled}, mcpSourceArgs(server)...)
		args = append(args, remote.String())
		if previous != "" {
			statement = `UPDATE mcp_tool_exposure SET revision=?,enabled=? WHERE source_id=` + mcpSourceIDQuery + ` AND tool_name=? AND revision=?`
			args = append(args, previous)
		}
		res, err := m.db.connection(ctx).ExecContext(ctx, statement, args...)
		if err != nil {
			return fmt.Errorf("sqlite: set mcp tool exposure: %w", err)
		}
		count, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return mcpapp.ErrDirectoryRevisionConflict
		}
		return nil
	})
}
