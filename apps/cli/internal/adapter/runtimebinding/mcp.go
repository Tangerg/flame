package runtimebinding

import (
	"context"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) Servers(ctx context.Context) ([]protocol.MCPServer, error) {
	return catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.MCPServer], error) {
		return r.client.ListMCPServers(ctx, protocol.ListMCPServersRequest{PageQuery: page})
	}, func(server protocol.MCPServer) string { return server.Name })
}

func (r *Connection) Executables(ctx context.Context) ([]protocol.Executable, error) {
	return catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Executable], error) {
		return r.client.ListExecutables(ctx, page)
	}, func(program protocol.Executable) string { return program.ID })
}

func (r *Connection) CreateServer(ctx context.Context, draft protocol.MCPServerDraft) error {
	_, err := r.change(ctx, "mcp.create", draft.Name, draft, r.client.CreateMCPServer)
	return err
}

func (r *Connection) UpdateServer(ctx context.Context, update protocol.UpdateMCPServerRequest) error {
	_, err := r.change(ctx, "mcp.update", update.Server, update, r.client.UpdateMCPServer)
	return err
}

func (r *Connection) DeleteServer(ctx context.Context, target protocol.MCPServerTarget) error {
	_, err := r.change(ctx, "mcp.delete", target.Server, target, r.client.DeleteMCPServer)
	return err
}

func (r *Connection) ReconnectServer(ctx context.Context, target protocol.MCPServerTarget) error {
	_, err := r.change(ctx, "mcp.reconnect", target.Server, target, r.client.ReconnectMCPServer)
	return err
}

func (r *Connection) TestServer(ctx context.Context, draft protocol.MCPServerDraft) (protocol.MCPStatus, error) {
	result, err := r.ask(ctx, "mcp.test", protocol.TestMCPServerRequest{Draft: &draft}, r.client.TestMCPServer)
	if err != nil {
		return protocol.MCPStatus{}, err
	}
	if result == nil {
		return protocol.MCPStatus{}, runtimeContractViolation("test MCP server returned nil")
	}
	return *result, nil
}

func (r *Connection) OpenAuthorization(ctx context.Context, server protocol.MCPServer) (mcp.AuthorizationReference, error) {
	const method = "mcp.authorize"
	request := mcp.Target(server)
	if server.CurrentAttemptID != "" {
		// The directory identifies the sign-in to follow, but only the
		// command ledger can settle a lost reply to our earlier start.
		commands, err := r.Journal()
		if err != nil {
			return mcp.AuthorizationReference{}, err
		}
		earlier, err := commands.Find(method, server.Name)
		if err != nil {
			return mcp.AuthorizationReference{}, err
		}
		if earlier != nil {
			delivery := r.command(method, request, r.client.AuthorizeMCPServer)
			if _, err := commands.Withdraw(ctx, *earlier, delivery.Settlement); err != nil {
				return mcp.AuthorizationReference{}, err
			}
		}
		return mcp.AuthorizationReference{ID: server.CurrentAttemptID, Server: server.Name}, nil
	}
	result, err := r.change(ctx, method, request.Server, request, r.client.AuthorizeMCPServer)
	if err != nil {
		return mcp.AuthorizationReference{}, err
	}
	if result == nil || result.Server != request.Server {
		return mcp.AuthorizationReference{}, runtimeContractViolation("start MCP authorization did not identify the server")
	}
	reference := mcp.AuthorizationReference{ID: result.ID, Server: result.Server}
	if err := reference.Validate(); err != nil {
		return mcp.AuthorizationReference{}, runtimeContractViolation("start MCP authorization returned an invalid reference: %v", err)
	}
	return reference, nil
}

func (r *Connection) WaitForAuthorization(ctx context.Context, reference mcp.AuthorizationReference, observed string) (protocol.MCPAuthDetail, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := r.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicMCP}}})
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
	if attempt.Server != reference.Server {
		return protocol.MCPAuthDetail{}, runtimeContractViolation("get MCP authorization returned server %q for %q", attempt.Server, reference.Server)
	}
	return *result, nil
}
