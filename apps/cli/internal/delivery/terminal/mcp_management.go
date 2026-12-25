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
	subject := "the MCP tools"
	if label != "" {
		subject += " of " + label
	}
	m.reader.show(&readerQuery{
		subject: subject, follows: followsTopic(protocol.TopicMCP),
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
		purpose, _, _ := strings.Cut(strings.TrimSpace(tool.Description), "\n")
		if tool.Title != "" {
			purpose = tool.Title
		}
		table.rows = append(table.rows, []string{tool.Name, names[tool.ServerID], notOffered(tool.Exposure), purpose})
	}
	return readerDocument{
		Title: title, Detail: countedNoun(len(tools), "tool") + format.Separator + "/mcp-tools <server> for full descriptions",
		Sections: []toolSection{table.section("")},
	}
}

// notOffered says why a model does not get a tool.
func notOffered(exposure protocol.MCPExposure) string {
	switch {
	case !exposure.Enabled:
		return "turned off"
	case !exposure.Available:
		return "not available"
	default:
		return ""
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
		if reason := notOffered(tool.Exposure); reason != "" {
			heading += format.Separator + "not offered: " + reason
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
	return m.loadEditableMCPServer(strings.TrimSpace(argument), func(server protocol.MCPServer) {
		m.openMCPServerForm(mcpFormUpdate, server)
	})
}

func (m *mcpScreens) loadEditableMCPServer(label string, apply func(protocol.MCPServer)) error {
	presentation := m.session.context
	started := m.tasks.announcing(m, "loading the MCP server "+label).application(mcpOperation,
		func(ctx context.Context) (protocol.MCPServer, error) {
			return m.server(ctx, label)
		},
		func(server protocol.MCPServer, err error) {
			if err != nil {
				warnFailed(m, "load the MCP server "+label, err)
				return
			}
			if !m.session.context.current(presentation) {
				m.warn(repeatInSession)
				return
			}
			if !server.Editable {
				m.warn("a plugin provides this server, change it with flame plugins configure")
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
	return m.loadEditableMCPServer(strings.TrimSpace(argument), func(server protocol.MCPServer) {
		target := mcp.Target(server)
		label := mcp.ServerLabel(server)
		m.confirm("Delete this MCP server and its live connection?", "Delete permanently", label, func() {
			server := "the MCP server " + label
			m.runMCPChange(wording{doing: "deleting " + server, done: "deleted " + server, do: "delete " + server}, func(ctx context.Context) error {
				return m.service.DeleteServer(ctx, target)
			})
		})
	})
}

func (m *mcpScreens) ReconnectMCPServer(argument string) error {
	label := strings.TrimSpace(argument)
	named := "the MCP server " + label
	m.runMCPChange(wording{doing: "asking " + named + " to reconnect", done: named + " is reconnecting", do: "reconnect " + named}, func(ctx context.Context) error {
		server, err := m.server(ctx, label)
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

const (
	mcpToolEnable  = "enable"
	mcpToolDisable = "disable"
)

func (m *mcpScreens) ConfigureMCPTool(arguments string) error {
	parts := strings.Fields(arguments)
	if len(parts) != mcpToolCommandArguments {
		return errCommandUsage
	}
	label := parts[0]
	name, action := parts[1], parts[2]
	switch action {
	case mcpToolEnable, mcpToolDisable:
		tool := label + "/" + name
		change := wording{doing: "enabling " + tool, done: "enabled " + tool, do: "enable " + tool}
		if action == mcpToolDisable {
			change = wording{doing: "disabling " + tool, done: "disabled " + tool, do: "disable " + tool}
		}
		m.runMCPChange(change, func(ctx context.Context) error {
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
			return errors.New("the server does not offer this tool")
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
				warnFailed(m, "remember global "+action+" for "+label+"/"+name, err)
				return
			}
			if err := m.setApprovalRule(request); err != nil {
				m.warn(err.Error())
			}
		}) {
			return approvalRuleOperation.busy()
		}
	default:
		return errors.New("tool action must be enable, disable, allow, or deny")
	}
	return nil
}
