package terminal

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const mcpToolCommandArguments = 3

type mcpScreens struct {
	screenHost
	service                    MCPManagement
	form                       *mcpFormFlow
	pendingAuthorizationStarts map[string]mcpAuthorizationStart
	setApprovalRule            func(protocol.PutRuleRequest) error
}

func (m *mcpScreens) server(ctx context.Context, label string) (protocol.MCPServer, error) {
	servers, err := m.service.Servers(ctx)
	if err != nil {
		return protocol.MCPServer{}, err
	}
	return mcp.Resolve(servers, label)
}

func (m *mcpScreens) ShowMCPTools(argument string) {
	label := strings.TrimSpace(argument)
	m.reader.show(&readerQuery{
		status: "loading MCP tools", follows: followsTopic(protocol.TopicMCP),
		read: func(ctx context.Context) (readerDocument, error) {
			servers, err := m.service.Servers(ctx)
			if err != nil {
				return readerDocument{}, err
			}
			if label == "" {
				tools, err := m.service.Tools(ctx, "")
				if err != nil {
					return readerDocument{}, err
				}
				return mcpToolsOverview(servers, tools), nil
			}
			server, err := mcp.Resolve(servers, label)
			if err != nil {
				return readerDocument{}, err
			}
			tools, err := m.service.Tools(ctx, server.ID)
			if err != nil {
				return readerDocument{}, err
			}
			return mcpToolsDocument(server.Name, tools)
		},
	})
}

func mcpToolsOverview(servers []protocol.MCPServer, tools []protocol.MCPTool) readerDocument {
	const title = "MCP tools"
	if len(tools) == 0 {
		return paragraphDocument(title, "", []string{"No MCP server provides a tool."})
	}
	names := make(map[string]string, len(servers))
	for _, server := range servers {
		names[server.ID] = server.Name
	}
	table := factTable{columns: []factColumn{{}, {title: "Server"}, {title: "Not offered"}, {title: "Purpose"}}}
	for _, tool := range tools {
		withheld := ""
		if !tool.Exposure.Effective {
			withheld = tool.Exposure.Reason
		}
		purpose, _, _ := strings.Cut(strings.TrimSpace(tool.Description), "\n")
		if tool.Title != "" {
			purpose = tool.Title
		}
		table.rows = append(table.rows, []string{tool.Name, names[tool.ServerID], withheld, purpose})
	}
	return readerDocument{
		Title: title, Detail: countedNoun(len(tools), "tool") + format.Separator + "/mcp-tools <server> for full descriptions",
		Sections: []toolSection{table.section("")},
	}
}

func mcpToolsDocument(server string, tools []protocol.MCPTool) (readerDocument, error) {
	title := "MCP tools" + format.Separator + server
	if len(tools) == 0 {
		return paragraphDocument(title, "", []string{"This server provides no tools."}), nil
	}
	sections := make([]toolSection, 0, len(tools)*2)
	for _, tool := range tools {
		heading := tool.Name
		if tool.Title != "" {
			heading += format.Separator + tool.Title
		}
		if !tool.Exposure.Effective {
			heading += format.Separator + "not offered: " + tool.Exposure.Reason
		}
		sections = append(sections, toolSection{Title: heading, Style: toolSectionParagraph, Text: tool.Description})
		if len(tool.Conflicts) > 0 {
			sources := make([]string, 0, len(tool.Conflicts))
			for _, ref := range tool.Conflicts {
				source := conversation.RuleToolLabel(ref)
				sources = append(sources, source)
			}
			sections = append(sections, toolSection{Title: "Instance-qualified model name", Style: toolSectionParagraph, Text: tool.ModelName + " distinguishes this source from " + strings.Join(sources, ", ")})
		}
		if tool.Input != nil {
			schema, err := json.Marshal(tool.Input, jsontext.WithIndent("  "), json.Deterministic(true))
			if err != nil {
				return readerDocument{}, fmt.Errorf("format MCP tool %s input schema: %w", tool.Name, err)
			}
			sections = append(sections, jsonSection("Input schema", string(schema)))
		}
	}
	return readerDocument{Title: title, Detail: countedNoun(len(tools), "tool"), Sections: sections}, nil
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
	if strings.TrimSpace(argument) == "" {
		return errors.New("usage: /mcp-edit <server>")
	}
	return m.loadEditableMCPServer(strings.TrimSpace(argument), func(server protocol.MCPServer) {
		m.openMCPServerForm(mcpFormUpdate, server)
	})
}

func (m *mcpScreens) loadEditableMCPServer(label string, apply func(protocol.MCPServer)) error {
	presentation := m.session.context
	m.status.notify("loading MCP server " + label)
	started := m.tasks.application(mcpOperation,
		func(ctx context.Context) (protocol.MCPServer, error) {
			return m.server(ctx, label)
		},
		func(server protocol.MCPServer, err error) {
			if err != nil {
				m.message("load MCP server failed: " + err.Error())
				return
			}
			if !m.session.context.current(presentation) {
				m.message("MCP server loaded after the active session changed; repeat the command to continue")
				return
			}
			if !server.Editable {
				m.message("Use flame plugins configure to change this installation’s connection")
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
	if strings.TrimSpace(argument) == "" {
		return errors.New("usage: /mcp-delete <server>")
	}
	return m.loadEditableMCPServer(strings.TrimSpace(argument), func(server protocol.MCPServer) {
		target := mcp.Target(server)
		label := mcp.ServerLabel(server)
		m.confirm("Delete MCP server", "Delete "+label+" and its live connection?", "Delete permanently", "", func() {
			m.runMCPAck("deleting MCP server "+label, func(ctx context.Context) error {
				return m.service.DeleteServer(ctx, target)
			})
		})
	})
}

func (m *mcpScreens) ReconnectMCPServer(argument string) error {
	if strings.TrimSpace(argument) == "" {
		return errors.New("usage: /mcp-reconnect <server>")
	}
	label := strings.TrimSpace(argument)
	m.runMCPAck("requesting MCP reconnect "+label, func(ctx context.Context) error {
		server, err := m.server(ctx, label)
		if err != nil {
			return err
		}
		return m.service.ReconnectServer(ctx, mcp.Target(server))
	})
	return nil
}

func (m *mcpScreens) runMCPAck(label string, command func(context.Context) error) {
	m.status.notify(label)
	started := m.tasks.admissionMutation(mcpOperation,
		func(ctx context.Context) (struct{}, error) { return struct{}{}, command(ctx) },
		func(_ struct{}, err error) {
			if err != nil {
				m.message(label + " failed: " + err.Error())
				return
			}
			m.message(label + " accepted")
		},
	)
	if !started {
		m.message(mcpOperation.busy().Error())
	}
}

const (
	mcpToolEnable  = "enable"
	mcpToolDisable = "disable"
)

func (m *mcpScreens) ConfigureMCPTool(arguments string) error {
	parts := strings.Fields(arguments)
	if len(parts) != mcpToolCommandArguments {
		return errors.New("usage: /mcp-tool <server> <tool> <enable|disable|allow|deny>")
	}
	label := parts[0]
	name, action := parts[1], parts[2]
	switch action {
	case mcpToolEnable, mcpToolDisable:
		m.runMCPAck("setting tool exposure "+label+"/"+name, func(ctx context.Context) error {
			server, err := m.server(ctx, label)
			if err != nil {
				return err
			}
			tools, err := m.service.Tools(ctx, server.ID)
			if err != nil {
				return err
			}
			for _, entry := range tools {
				if entry.Name == name {
					return m.service.SetToolExposure(ctx, protocol.SetMCPToolExposureRequest{ServerID: server.ID, ToolID: entry.ID, Version: entry.Exposure.Version, Enabled: action == mcpToolEnable})
				}
			}
			return fmt.Errorf("MCP tool %q is unavailable", name)
		})
	case string(protocol.ApprovalRuleDecisionAllow), string(protocol.ApprovalRuleDecisionDeny):
		workspaceID := m.session.current.Workspace.ID
		if !m.tasks.session(approvalRuleOperation, func(ctx context.Context) (protocol.PutRuleRequest, error) {
			server, err := m.server(ctx, label)
			if err != nil {
				return protocol.PutRuleRequest{}, err
			}
			identity, err := m.service.PublishedMCPTool(ctx, workspaceID, server.ID, name)
			if err != nil {
				return protocol.PutRuleRequest{}, err
			}
			rules, err := m.service.ListRules(ctx, "")
			if err != nil {
				return protocol.PutRuleRequest{}, err
			}
			request := protocol.PutRuleRequest{RulesVersion: rules.Version, Spec: protocol.RuleSpec{RuleScope: protocol.RuleScope{Scope: protocol.ApprovalRuleScopeGlobal}, Tool: identity, Subject: protocol.MatchSubject{Kind: protocol.ApprovalSubjectAll}, Decision: protocol.ApprovalRuleDecision(action)}}
			for _, rule := range rules.Data {
				if rule.Scope == request.Spec.Scope && rule.Tool == identity && rule.Subject.Kind == protocol.ApprovalSubjectAll {
					request.RuleID = rule.ID
					break
				}
			}
			return request, nil
		}, func(request protocol.PutRuleRequest, err error) {
			if err != nil {
				m.message(err.Error())
				return
			}
			if err := m.setApprovalRule(request); err != nil {
				m.message(err.Error())
			}
		}) {
			return approvalRuleOperation.busy()
		}
	default:
		return errors.New("tool action must be enable, disable, allow, or deny")
	}
	return nil
}
