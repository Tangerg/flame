package runtimebinding

import (
	"context"
	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ListDiagnosticTools(ctx context.Context) ([]workspace.DiagnosticToolDescriptor, error) {
	var values []protocol.Tool
	var pages pagination.Traversal
	for {
		result, err := r.client.ListTools(ctx, protocol.ListToolsRequest{PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}, DiagnosticOnly: true}, r.callOptions())
		if err != nil {
			return nil, classifyError(err)
		}
		if err = pages.Advance(result.NextCursor); err != nil {
			return nil, runtimeContractViolation("list diagnostic tools: %v", err)
		}
		values = append(values, result.Data...)
		if result.NextCursor == "" {
			break
		}
	}
	tools := make([]workspace.DiagnosticToolDescriptor, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for index, value := range values {
		if !value.Diagnostic || !value.Available || value.Identity.Origin != protocol.ToolBuiltin || value.Safety != protocol.ToolRead {
			return nil, runtimeContractViolation(
				"list diagnostic tools item %d is not safe for direct invocation: %q",
				index+1,
				value.Safety,
			)
		}
		schema, marshalErr := encodeProjection(value.Input)
		if marshalErr != nil {
			return nil, runtimeContractViolation("list diagnostic tools item %d has an invalid schema: %v", index+1, marshalErr)
		}
		descriptor := workspace.DiagnosticToolDescriptor{
			Identity: value.Identity, Name: value.Name, Description: value.Description,
			Schema: schema,
		}
		if err := descriptor.Validate(); err != nil {
			return nil, runtimeContractViolation("list diagnostic tools item %d is invalid: %v", index+1, err)
		}
		if _, duplicate := seen[descriptor.Name]; duplicate {
			return nil, runtimeContractViolation("list diagnostic tools repeats %q", descriptor.Name)
		}
		seen[descriptor.Name] = struct{}{}
		tools = append(tools, descriptor)
	}
	return tools, nil
}

func (r *Connection) InvokeDiagnosticTool(ctx context.Context, invocation workspace.DiagnosticToolInvocation) (workspace.DiagnosticToolResult, error) {
	if err := invocation.Validate(); err != nil {
		return workspace.DiagnosticToolResult{}, err
	}
	value, err := r.client.InspectTool(ctx, protocol.InspectToolRequest{
		Tool: invocation.Tool.Identity, Arguments: invocation.Arguments, WorkspaceID: invocation.WorkspaceID,
	}, r.callOptions())
	if err != nil {
		return workspace.DiagnosticToolResult{}, classifyError(err)
	}
	if value.Tool != invocation.Tool.Identity {
		return workspace.DiagnosticToolResult{}, runtimeContractViolation("diagnostic result names another tool")
	}
	result := workspace.DiagnosticToolResult{JSON: value.Output}
	if err := result.Validate(); err != nil {
		return workspace.DiagnosticToolResult{}, runtimeContractViolation("diagnostic tool returned an invalid result: %v", err)
	}
	return result, nil
}
