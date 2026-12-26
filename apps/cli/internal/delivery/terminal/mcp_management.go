package terminal

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type mcpScreens struct {
	screenHost
	service                    MCPManagement
	form                       *mcpFormFlow
	pendingAuthorizationStarts map[string]mcpAuthorizationStart
}

func (m *mcpScreens) server(ctx context.Context, name string) (protocol.MCPServer, error) {
	servers, err := m.service.Servers(ctx)
	if err != nil {
		return protocol.MCPServer{}, err
	}
	return mcp.Named(servers, name)
}

func didNotConnect(server string, problem *protocol.FailureData) string {
	return server + " did not connect: " + failure.Explain(problem)
}

func (m *mcpScreens) OpenMCPCreateForm() error {
	m.openMCPServerForm(mcpFormCreate, protocol.MCPServer{})
	return nil
}

func (m *mcpScreens) OpenMCPProbeForm() error {
	m.openMCPServerForm(mcpFormProbe, protocol.MCPServer{})
	return nil
}

func (m *mcpScreens) EditMCPServer(argument string) error {
	return m.loadMCPServer(strings.TrimSpace(argument), func(server protocol.MCPServer) {
		m.openMCPServerForm(mcpFormUpdate, server)
	})
}

func (m *mcpScreens) loadMCPServer(name string, apply func(protocol.MCPServer)) error {
	presentation := m.session.context
	started := m.tasks.announcing(m, "loading the MCP server "+name).application(mcpOperation,
		func(ctx context.Context) (protocol.MCPServer, error) {
			return m.server(ctx, name)
		},
		func(server protocol.MCPServer, err error) {
			if err != nil {
				warnFailed(m, "load the MCP server "+name, err)
				return
			}
			if !m.session.context.current(presentation) {
				m.warn(repeatInSession)
				return
			}
			apply(server)
		},
	)
	if !started {
		return mcpOperation.busy()
	}
	return nil
}

func (m *mcpScreens) PrepareDeleteMCPServer(argument string) error {
	return m.loadMCPServer(strings.TrimSpace(argument), func(server protocol.MCPServer) {
		m.confirm("Delete this MCP server and its live connection?", "Delete permanently", server.Name, func() {
			named := "the MCP server " + server.Name
			m.runMCPChange(wording{doing: "deleting " + named, done: "deleted " + named, do: "delete " + named}, func(ctx context.Context) error {
				return m.service.DeleteServer(ctx, mcp.Target(server))
			})
		})
	})
}

func (m *mcpScreens) ReconnectMCPServer(argument string) error {
	name := strings.TrimSpace(argument)
	named := "the MCP server " + name
	m.runMCPChange(wording{doing: "asking " + named + " to reconnect", done: named + " is reconnecting", do: "reconnect " + named}, func(ctx context.Context) error {
		server, err := m.server(ctx, name)
		if err != nil {
			return err
		}
		return m.service.ReconnectServer(ctx, mcp.Target(server))
	})
	return nil
}

func (m *mcpScreens) runMCPChange(change wording, command func(context.Context) error) {
	started := m.tasks.announcing(m, change.doing).admissionMutation(mcpOperation,
		func(ctx context.Context) (struct{}, error) { return struct{}{}, command(ctx) },
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(m, change.do, err)
				return
			}
			m.tell(change.done)
		},
	)
	if !started {
		m.warn(mcpOperation.busy().Error())
	}
}
