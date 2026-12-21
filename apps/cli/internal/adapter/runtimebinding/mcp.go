package runtimebinding

import (
	"context"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) Servers(ctx context.Context) ([]protocol.MCPServer, error) {
	return catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.MCPServer], error) {
		return r.client.ListMCPServers(ctx, protocol.ListMCPServersRequest{PageQuery: page})
	}, func(server protocol.MCPServer) string { return server.ID })
}

func (r *Connection) Executables(ctx context.Context) ([]protocol.Executable, error) {
	return catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Executable], error) {
		return r.client.ListExecutables(ctx, page)
	}, func(program protocol.Executable) string { return program.ID })
}

func (r *Connection) CreateServer(ctx context.Context, commandID authoring.CommandID, candidate protocol.MCPServerDraft, mode mutation.Delivery) error {
	options, err := r.originalCommandOptions(commandID)
	if err != nil {
		return err
	}
	_, err = r.deliver(ctx, mode, "mcp.create", options, func() (*protocol.MCPServer, error) { return r.client.CreateMCPServer(ctx, candidate, options) })
	return err
}

func (r *Connection) UpdateServer(ctx context.Context, commandID authoring.CommandID, update protocol.UpdateMCPServerRequest, mode mutation.Delivery) error {
	options, err := r.originalCommandOptions(commandID)
	if err != nil {
		return err
	}
	_, err = r.deliver(ctx, mode, "mcp.update", options, func() (*protocol.MCPServer, error) { return r.client.UpdateMCPServer(ctx, update, options) })
	return err
}

func (r *Connection) DeleteServer(ctx context.Context, target protocol.MCPServerTarget) error {
	_, err := r.submit(ctx, "mcp.delete", target, r.client.DeleteMCPServer)
	return classifyError(err)
}

func (r *Connection) ReconnectServer(ctx context.Context, target protocol.MCPServerTarget) error {
	_, err := r.submit(ctx, "mcp.reconnect", target, r.client.ReconnectMCPServer)
	return classifyError(err)
}

func (r *Connection) TestServer(ctx context.Context, key authoring.CommandID, candidate protocol.MCPServerDraft, mode mutation.Delivery) (protocol.ProbeState, error) {
	options, err := r.originalCommandOptions(key)
	if err != nil {
		return "", err
	}
	result, err := r.deliver(ctx, mode, "mcp.test", options, func() (*protocol.Probe, error) {
		return r.client.TestMCPServer(ctx, protocol.TestMCPServerRequest{Draft: &candidate}, options)
	})
	if err != nil {
		return "", err
	}
	if result == nil || result.Target.ID != candidate.Name {
		return "", runtimeContractViolation("MCP probe did not identify the candidate")
	}
	return result.State, nil
}

func (r *Connection) Tools(ctx context.Context, serverID string) ([]protocol.MCPTool, error) {
	values, err := catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.MCPTool], error) {
		return r.client.ListMCPTools(ctx, protocol.ListMCPToolsRequest{PageQuery: page, ServerID: serverID})
	}, func(tool protocol.MCPTool) string { return tool.ID })
	if err != nil {
		return nil, err
	}
	for _, entry := range values {
		if serverID != "" && entry.ServerID != serverID {
			return nil, runtimeContractViolation("list MCP tools for %q returned a tool from %q", serverID, entry.ServerID)
		}
	}
	return values, nil
}

func (r *Connection) PublishedMCPTool(ctx context.Context, workspaceID, serverID, name string) (protocol.ToolID, error) {
	tools, err := catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Tool], error) {
		return r.client.ListTools(ctx, protocol.ListToolsRequest{PageQuery: page, WorkspaceID: workspaceID})
	}, func(row protocol.Tool) string { return row.Name })
	if err != nil {
		return protocol.ToolID{}, err
	}
	for _, row := range tools {
		tool := row.Identity
		if row.Available && tool.Origin == protocol.ToolMCP && tool.Name == name && tool.ServerID == serverID {
			return tool, nil
		}
	}
	return protocol.ToolID{}, fmt.Errorf("MCP tool %q is unavailable", name)
}

func (r *Connection) StartAuthorization(ctx context.Context, commandID authoring.CommandID, request protocol.MCPServerTarget, mode mutation.Delivery) (mcp.AuthorizationReference, error) {
	options, err := r.originalCommandOptions(commandID)
	if err != nil {
		return mcp.AuthorizationReference{}, err
	}
	result, err := r.deliver(ctx, mode, "mcp.authorize", options, func() (*protocol.MCPAuthorization, error) { return r.client.AuthorizeMCPServer(ctx, request, options) })
	if err != nil {
		return mcp.AuthorizationReference{}, err
	}
	if result == nil || result.ServerID != request.ServerID {
		return mcp.AuthorizationReference{}, runtimeContractViolation("start MCP authorization did not identify the server")
	}
	reference := mcp.AuthorizationReference{ID: result.ID, Server: result.ServerID}
	if err := reference.Validate(); err != nil {
		return mcp.AuthorizationReference{}, runtimeContractViolation("start MCP authorization returned an invalid reference: %v", err)
	}
	return reference, nil
}

func (r *Connection) WaitForAuthorization(ctx context.Context, reference mcp.AuthorizationReference, observed string) (protocol.MCPAuthDetail, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := r.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicMCP}, {Name: protocol.TopicPlugins}}})
	if err != nil {
		return protocol.MCPAuthDetail{}, err
	}
	next, stop := iter.Pull2(stream)
	defer stop()
	for {
		attempt, err := r.GetAuthorization(ctx, reference)
		if err != nil || attempt.Attempt.FinishedAt != nil || attempt.Attempt.Version != observed {
			return attempt, err
		}
		if _, err, ok := next(); err != nil {
			return protocol.MCPAuthDetail{}, err
		} else if !ok {
			return protocol.MCPAuthDetail{}, fmt.Errorf("%w: MCP authorization change stream ended", conversation.ErrDisconnected)
		}
	}
}

func (r *Connection) GetAuthorization(ctx context.Context, reference mcp.AuthorizationReference) (protocol.MCPAuthDetail, error) {
	if err := reference.Validate(); err != nil {
		return protocol.MCPAuthDetail{}, fmt.Errorf("get MCP authorization: %w", err)
	}
	request := protocol.MCPAuthorizationRequest{AttemptID: reference.ID}
	result, err := r.client.GetMCPAuthorization(ctx, request)
	if err != nil {
		return protocol.MCPAuthDetail{}, classifyError(err)
	}
	if result == nil {
		return protocol.MCPAuthDetail{}, runtimeContractViolation("get MCP authorization returned nil")
	}
	attempt := result.Attempt
	if attempt.FinishedAt != nil && attempt.FinishedAt.Before(attempt.CreatedAt) {
		return protocol.MCPAuthDetail{}, runtimeContractViolation("get MCP authorization returned an attempt that finished before it started")
	}
	if err := requireIdentity("get MCP authorization", attempt.ID, reference.ID); err != nil {
		return protocol.MCPAuthDetail{}, err
	}
	if attempt.ServerID != reference.Server {
		return protocol.MCPAuthDetail{}, runtimeContractViolation("get MCP authorization returned server %q for %q", attempt.ServerID, reference.Server)
	}
	return *result, nil
}

func (r *Connection) SetToolExposure(ctx context.Context, request protocol.SetMCPToolExposureRequest) error {
	result, err := r.submit(ctx, "mcp.setExposure", request, r.client.SetMCPToolExposure)
	if err != nil {
		return classifyError(err)
	}
	if result == nil || result.ServerID != request.ServerID || result.ToolID != request.ToolID || result.Enabled != request.Enabled {
		return runtimeContractViolation("MCP exposure did not identify the admitted choice")
	}
	return nil
}
