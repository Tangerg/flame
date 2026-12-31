package runtimebinding

import (
	"context"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) Servers(ctx context.Context) ([]protocol.MCPServer, error) {
	return c.catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.MCPServer], error) {
		return c.client.ListMCPServers(ctx, protocol.ListMCPServersRequest{PageQuery: page})
	}, func(server protocol.MCPServer) string { return server.Name })
}

func (c *Connection) Executables(ctx context.Context) ([]protocol.Executable, error) {
	return c.catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Executable], error) {
		return c.client.ListExecutables(ctx, page)
	}, func(program protocol.Executable) string { return program.ID })
}

func (c *Connection) CreateServer(ctx context.Context, draft protocol.MCPServerDraft) error {
	_, err := c.change(ctx, "mcp.create", draft.Name, draft, c.client.CreateMCPServer)
	return err
}

func (c *Connection) UpdateServer(ctx context.Context, update protocol.UpdateMCPServerRequest) error {
	_, err := c.change(ctx, "mcp.update", update.Server, update, c.client.UpdateMCPServer)
	return err
}

func (c *Connection) DeleteServer(ctx context.Context, target protocol.MCPServerTarget) error {
	_, err := c.change(ctx, "mcp.delete", target.Server, target, c.client.DeleteMCPServer)
	return err
}

func (c *Connection) ReconnectServer(ctx context.Context, target protocol.MCPServerTarget) error {
	_, err := c.change(ctx, "mcp.reconnect", target.Server, target, c.client.ReconnectMCPServer)
	return err
}

func (c *Connection) TestServer(ctx context.Context, draft protocol.MCPServerDraft) (protocol.MCPStatus, error) {
	result, err := c.ask(ctx, "mcp.test", protocol.TestMCPServerRequest{Draft: &draft}, c.client.TestMCPServer)
	if err != nil {
		return protocol.MCPStatus{}, err
	}
	if result == nil {
		return protocol.MCPStatus{}, runtimeContractViolation("test MCP server returned nil")
	}
	return *result, nil
}

func (c *Connection) OpenAuthorization(ctx context.Context, server protocol.MCPServer) (mcp.AuthorizationReference, error) {
	const method = "mcp.authorize"
	request := mcp.Target(server)
	if server.CurrentAttemptID != "" {
		// The directory identifies the sign-in to follow, but only the
		// command ledger can settle a lost reply to our earlier start.
		commands, err := c.Journal()
		if err != nil {
			return mcp.AuthorizationReference{}, err
		}
		earlier, err := commands.Find(method, server.Name)
		if err != nil {
			return mcp.AuthorizationReference{}, err
		}
		if earlier != nil {
			delivery := c.command(method, request, c.client.AuthorizeMCPServer)
			if _, err := commands.Withdraw(ctx, *earlier, delivery.Settlement); err != nil {
				return mcp.AuthorizationReference{}, err
			}
		}
		return mcp.AuthorizationReference{ID: server.CurrentAttemptID, Server: server.Name}, nil
	}
	result, err := c.change(ctx, method, request.Server, request, c.client.AuthorizeMCPServer)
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

func (c *Connection) WaitForAuthorization(ctx context.Context, reference mcp.AuthorizationReference, observed string) (protocol.MCPAuthDetail, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := c.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicMCP}}})
	if err != nil {
		return protocol.MCPAuthDetail{}, err
	}
	next, stop := iter.Pull2(stream)
	defer stop()
	for {
		attempt, err := c.GetAuthorization(ctx, reference)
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

func (c *Connection) GetAuthorization(ctx context.Context, reference mcp.AuthorizationReference) (protocol.MCPAuthDetail, error) {
	if err := reference.Validate(); err != nil {
		return protocol.MCPAuthDetail{}, fmt.Errorf("get MCP authorization: %w", err)
	}
	request := protocol.MCPAuthorizationRequest{AttemptID: reference.ID}
	result, err := c.client.GetMCPAuthorization(ctx, request)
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
