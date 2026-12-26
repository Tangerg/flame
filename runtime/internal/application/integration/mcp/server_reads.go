package mcp

import (
	"context"
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
)

func (c *Coordinator) Servers(ctx context.Context) ([]Server, error) {
	servers, err := c.connector.List(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(servers, func(first, second mcpserver.Server) int { return first.Name.Compare(second.Name) })
	active, err := c.connector.CurrentAuthorizations(ctx)
	if err != nil {
		return nil, err
	}
	statuses := make(map[mcpserver.Name]mcpserver.ConnectionStatus)
	for _, status := range c.connections.Statuses() {
		statuses[status.Server] = status
	}
	out := make([]Server, 0, len(servers))
	for _, server := range servers {
		view := AcceptedServer(server)
		if status, realized := statuses[server.Name]; realized && server.Enabled {
			view.Status = status
		}
		view.CurrentAttemptID = active[server.Name].String()
		if view.Connection.Program.ID != "" {
			err := c.connections.CheckLaunch(ctx, server)
			if err != nil && !errors.Is(err, mcpserver.ErrLaunchForbidden) {
				return nil, err
			}
			view.Connection.ProgramEnabled = err == nil
		}
		out = append(out, view)
	}
	return out, nil
}

func (c *Coordinator) Programs(ctx context.Context) ([]Program, error) {
	return c.connections.Programs(ctx)
}

func (c *Coordinator) Process(ctx context.Context, id, version string, args []string, workspaceID, dir string) (mcpserver.StdioConnection, error) {
	programs, err := c.Programs(ctx)
	if err != nil {
		return mcpserver.StdioConnection{}, err
	}
	for _, program := range programs {
		if program.ID == id && program.Version == version && program.Enabled {
			return mcpserver.StdioConnection{Command: program.Path, Program: program.Program, Args: args, WorkspaceID: workspaceID, Dir: dir}, nil
		}
	}
	return mcpserver.StdioConnection{}, mcpserver.ErrLaunchForbidden
}
