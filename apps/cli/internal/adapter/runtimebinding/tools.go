package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) ListTools(ctx context.Context, workspaceID string) ([]protocol.Tool, error) {
	return c.catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Tool], error) {
		return c.client.ListTools(ctx, protocol.ListToolsRequest{PageQuery: page, WorkspaceID: workspaceID})
	}, func(tool protocol.Tool) string { return tool.Name })
}

func (c *Connection) SetToolEnabled(ctx context.Context, change protocol.ToolSwitch) error {
	accepted, err := c.change(ctx, "tools.setEnabled", change.Tool, change, c.client.SetToolEnabled)
	if err != nil {
		return err
	}
	if accepted == nil || *accepted != change {
		return runtimeContractViolation("the accepted tool switch differs from the requested one")
	}
	return nil
}

func (c *Connection) InspectTool(ctx context.Context, request protocol.InspectToolRequest) (protocol.Diagnostic, error) {
	result, err := c.client.InspectTool(ctx, request)
	if err != nil {
		return protocol.Diagnostic{}, classifyError(err)
	}
	if result == nil || result.Tool != request.Tool {
		return protocol.Diagnostic{}, runtimeContractViolation("the diagnostic result names another tool")
	}
	return *result, nil
}
