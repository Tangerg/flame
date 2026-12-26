package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ListTools(ctx context.Context, workspaceID string) ([]protocol.Tool, error) {
	return catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Tool], error) {
		return r.client.ListTools(ctx, protocol.ListToolsRequest{PageQuery: page, WorkspaceID: workspaceID})
	}, func(tool protocol.Tool) string { return tool.Name })
}

func (r *Connection) SetToolEnabled(ctx context.Context, change protocol.ToolSwitch) error {
	accepted, err := r.submit(ctx, "tools.setEnabled", change, r.client.SetToolEnabled)
	if err != nil {
		return classifyError(err)
	}
	if accepted == nil || *accepted != change {
		return runtimeContractViolation("the accepted tool switch differs from the requested one")
	}
	return nil
}

func (r *Connection) InspectTool(ctx context.Context, request protocol.InspectToolRequest) (protocol.Diagnostic, error) {
	result, err := r.client.InspectTool(ctx, request)
	if err != nil {
		return protocol.Diagnostic{}, classifyError(err)
	}
	if result == nil || result.Tool != request.Tool {
		return protocol.Diagnostic{}, runtimeContractViolation("the diagnostic result names another tool")
	}
	return *result, nil
}
