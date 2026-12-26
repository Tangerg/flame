package terminal

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type toolScreens struct {
	screenHost
	service         Tools
	setApprovalRule func(protocol.PutRuleRequest)
}

func toolName(tool protocol.Tool) string { return tool.Name }

func (t *toolScreens) find(ctx context.Context, workspaceID, name string) (protocol.Tool, error) {
	tools, err := t.service.ListTools(ctx, workspaceID)
	if err != nil {
		return protocol.Tool{}, err
	}
	return resolveByName(tools, name, "tool", toolName)
}

// toolSource is what tools come from: Flame itself, a plugin or an MCP server.
type toolSource struct {
	title  string
	server *protocol.MCPServer
	plugin *protocol.PluginInstallation
	tools  []protocol.Tool
}

func (s toolSource) isCalled(name string) bool {
	names := []string{s.title}
	if s.server != nil {
		names = append(names, s.server.ID, s.server.Name, mcp.ServerLabel(*s.server))
	}
	if s.plugin != nil {
		names = append(names, s.plugin.ID, s.plugin.Selected.Name)
	}
	return slices.ContainsFunc(names, func(known string) bool { return strings.EqualFold(known, name) })
}

// missing says why the source provides no tool right now, and which command
// helps.
func (s toolSource) missing() string {
	label := mcp.ServerLabel(*s.server)
	if s.server.Problem != nil {
		remedy := "/mcp-reconnect " + label + " tries again."
		if s.server.Problem.Recovery == protocol.RecoverReauthorize {
			remedy = "/" + mcpAuthorizationCommand + " " + label + " signs in."
		}
		return didNotConnect(s.title, s.server.Problem) + ".\n" + remedy
	}
	switch s.server.State {
	case protocol.MCPServerDisabled:
		return s.title + " is turned off."
	case protocol.MCPServerConnecting:
		return s.title + " is still connecting."
	case protocol.MCPServerDisconnected:
		return s.title + " is not connected.\n/mcp-reconnect " + label + " connects it."
	default:
		return s.title + " provides no tools."
	}
}

func readToolSources(ctx context.Context, service Tools, workspaceID string) ([]toolSource, error) {
	tools, err := service.ListTools(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	servers, err := service.Servers(ctx)
	if err != nil {
		return nil, err
	}
	plugins, err := service.ListPlugins(ctx)
	if err != nil {
		return nil, err
	}
	builtin := toolSource{title: "Built in"}
	sources := make([]toolSource, len(servers))
	for i := range servers {
		server := &servers[i]
		sources[i] = toolSource{title: server.Name, server: server}
		if server.Release == nil {
			continue
		}
		installed := slices.IndexFunc(plugins, func(plugin protocol.PluginInstallation) bool { return plugin.ID == server.Release.InstallationID })
		if installed >= 0 {
			sources[i].plugin, sources[i].title = &plugins[installed], plugins[installed].Selected.Title
		}
	}
	for _, tool := range tools {
		if tool.Identity.Origin == protocol.ToolBuiltin {
			builtin.tools = append(builtin.tools, tool)
			continue
		}
		provider := slices.IndexFunc(servers, func(server protocol.MCPServer) bool { return server.ID == tool.Identity.ServerID })
		if provider >= 0 {
			sources[provider].tools = append(sources[provider].tools, tool)
		}
	}
	slices.SortStableFunc(sources, func(a, b toolSource) int { return strings.Compare(strings.ToLower(a.title), strings.ToLower(b.title)) })
	return append([]toolSource{builtin}, sources...), nil
}

func (t *toolScreens) ShowTools(argument string) {
	name := strings.TrimSpace(argument)
	subject := "the tools"
	if name != "" {
		subject = "the tools for " + name
	}
	workspaceID := t.session.current.Workspace.ID
	t.reader.show(&readerQuery{
		subject: subject, follows: followsTopic(protocol.TopicTools, protocol.TopicMCP, protocol.TopicPlugins),
		read: func(ctx context.Context) (readerDocument, error) {
			sources, err := readToolSources(ctx, t.service, workspaceID)
			if err != nil {
				return readerDocument{}, err
			}
			if name == "" {
				return toolsOverview(sources), nil
			}
			return toolsNamed(sources, name)
		},
	})
}

func toolsOverview(sources []toolSource) readerDocument {
	var failing, provided []toolSection
	count := 0
	for _, source := range sources {
		if source.server != nil && source.server.Problem != nil {
			failing = append(failing, toolSection{Style: toolSectionParagraph, Text: source.missing()})
		}
		if len(source.tools) == 0 {
			continue
		}
		count += len(source.tools)
		table := factTable{columns: make([]factColumn, 3)}
		for _, tool := range source.tools {
			state := ""
			if !tool.Enabled {
				state = toolOff
			}
			purpose, _, _ := strings.Cut(strings.TrimSpace(tool.Description), "\n")
			table.rows = append(table.rows, []string{tool.Name, state, cmp.Or(tool.Title, purpose)})
		}
		provided = append(provided, table.section(source.title))
	}
	return readerDocument{
		Title: "Tools", Detail: countedNoun(count, "tool") + format.Separator + "/tools <name or source> for full descriptions",
		Sections: append(failing, provided...),
	}
}

// toolsNamed prefers the tool that has exactly this name to a source of that
// name, and that to the tools whose names begin with it.
func toolsNamed(sources []toolSource, name string) (readerDocument, error) {
	var beginning []protocol.Tool
	for _, source := range sources {
		for _, tool := range source.tools {
			if tool.Name == name {
				return toolsDocument(tool.Name, toolDetails(tool)), nil
			}
			if strings.HasPrefix(tool.Name, name) {
				beginning = append(beginning, tool)
			}
		}
	}
	var title string
	var sections []toolSection
	for _, source := range sources {
		if !source.isCalled(name) {
			continue
		}
		title = source.title
		if source.server != nil && (source.server.State != protocol.MCPServerReady || len(source.tools) == 0) {
			sections = append(sections, toolSection{Style: toolSectionParagraph, Text: source.missing()})
		}
		sections = append(sections, toolDetails(source.tools...)...)
	}
	switch {
	case len(sections) > 0:
		return toolsDocument(title, sections), nil
	case len(beginning) > 0:
		return toolsDocument(name, toolDetails(beginning...)), nil
	default:
		return readerDocument{}, fmt.Errorf("there is no tool or source %s", name)
	}
}

func toolsDocument(subject string, sections []toolSection) readerDocument {
	return readerDocument{Title: "Tools" + format.Separator + subject, Sections: sections}
}

func toolDetails(tools ...protocol.Tool) []toolSection {
	sections := make([]toolSection, 0, 2*len(tools))
	for _, tool := range tools {
		heading := []string{tool.Name}
		if tool.Title != "" {
			heading = append(heading, tool.Title)
		}
		if !tool.Enabled {
			heading = append(heading, toolOff)
		}
		if tool.Diagnostic {
			heading = append(heading, "/"+diagnosticCommand+" runs it")
		}
		sections = append(sections,
			toolSection{Title: strings.Join(heading, format.Separator), Style: toolSectionParagraph, Text: tool.Description},
			jsonSection("Input schema", prettyJSON(tool.Input)),
		)
	}
	return sections
}

const (
	toolCommandArguments = 2
	toolEnable           = "enable"
	toolDisable          = "disable"
	toolOff              = "off"
	diagnosticCommand    = "tool-invoke"
)

func (t *toolScreens) ConfigureTool(arguments string) error {
	parts := strings.Fields(arguments)
	if len(parts) != toolCommandArguments {
		return errCommandUsage
	}
	name, action := parts[0], parts[1]
	switch action {
	case toolEnable, toolDisable:
		return t.switchTool(name, action == toolEnable)
	case string(protocol.ApprovalRuleDecisionAllow), string(protocol.ApprovalRuleDecisionDeny):
		return t.decideAlways(name, protocol.ApprovalRuleDecision(action))
	default:
		return errors.New("tool action must be enable, disable, allow, or deny")
	}
}

func (t *toolScreens) switchTool(name string, enabled bool) error {
	change := wording{doing: "disabling ", done: "disabled ", do: "disable "}
	if enabled {
		change = wording{doing: "enabling ", done: "enabled ", do: "enable "}
	}
	workspaceID := t.session.current.Workspace.ID
	started := t.tasks.announcing(t, change.doing+name).admissionMutation(toolSwitchOperation,
		func(ctx context.Context) (protocol.Tool, error) {
			tool, err := t.find(ctx, workspaceID, name)
			if err != nil {
				return protocol.Tool{}, err
			}
			if tool.Identity.Origin == protocol.ToolBuiltin {
				return protocol.Tool{}, errors.New("a built-in tool is always enabled")
			}
			return tool, t.service.SetToolEnabled(ctx, protocol.ToolSwitch{Tool: tool.Identity, Enabled: enabled})
		},
		func(tool protocol.Tool, err error) {
			if err != nil {
				warnFailed(t, change.do+name, err)
				return
			}
			t.tell(change.done + tool.Name + " for new runs")
		},
	)
	if !started {
		return toolSwitchOperation.busy()
	}
	return nil
}

func (t *toolScreens) decideAlways(name string, decision protocol.ApprovalRuleDecision) error {
	workspaceID := t.session.current.Workspace.ID
	started := t.tasks.session(approvalRuleOperation,
		func(ctx context.Context) (protocol.PutRuleRequest, error) {
			tool, err := t.find(ctx, workspaceID, name)
			if err != nil {
				return protocol.PutRuleRequest{}, err
			}
			rules, err := t.service.ListRules(ctx, "")
			if err != nil {
				return protocol.PutRuleRequest{}, err
			}
			request := protocol.PutRuleRequest{Spec: protocol.RuleSpec{
				RuleScope: protocol.RuleScope{Scope: protocol.ApprovalRuleScopeGlobal}, Tool: tool.Identity,
				Subject: protocol.MatchSubject{Kind: protocol.ApprovalSubjectAll}, Decision: decision,
			}}
			for _, rule := range rules {
				if rule.RuleScope == request.Spec.RuleScope && rule.Tool == request.Spec.Tool && rule.Subject.Kind == request.Spec.Subject.Kind {
					request.Replaces = &protocol.RuleTarget{RuleID: rule.ID, Version: rule.Version}
				}
			}
			return request, nil
		},
		func(request protocol.PutRuleRequest, err error) {
			if err != nil {
				warnFailed(t, "remember global "+string(decision)+" for "+name, err)
				return
			}
			t.setApprovalRule(request)
		},
	)
	if !started {
		return approvalRuleOperation.busy()
	}
	return nil
}

func (t *toolScreens) InvokeDiagnosticTool(argument string) error {
	name, input, ok := splitCommandArgument(argument)
	if !ok {
		return errCommandUsage
	}
	arguments := jsontext.Value(cmp.Or(input, "{}"))
	if !arguments.IsValid() || arguments.Kind() != jsontext.KindBeginObject {
		return errors.New("the arguments must be a JSON object")
	}
	bound := t.session.current.Workspace
	type inspection struct {
		tool   protocol.Tool
		result protocol.Diagnostic
	}
	started := t.tasks.announcing(t, "running the diagnostic tool "+name).session(diagnosticToolOperation,
		func(ctx context.Context) (inspection, error) {
			tools, err := t.service.ListTools(ctx, bound.ID)
			if err != nil {
				return inspection{}, err
			}
			diagnostics := slices.DeleteFunc(tools, func(tool protocol.Tool) bool { return !tool.Diagnostic })
			tool, err := resolveByName(diagnostics, name, "diagnostic tool", toolName)
			if err != nil {
				return inspection{}, err
			}
			result, err := t.service.InspectTool(ctx, protocol.InspectToolRequest{Tool: tool.Identity, WorkspaceID: bound.ID, Arguments: arguments})
			return inspection{tool: tool, result: result}, err
		},
		func(inspected inspection, err error) {
			if err != nil {
				warnFailed(t, "run the diagnostic tool "+name, err)
				return
			}
			t.reader.open(nil, readerDocument{
				Title: "Diagnostic · " + inspected.tool.Name, Detail: bound.Path,
				Sections: []toolSection{jsonSection(resultSection, prettyJSON(inspected.result.Output))},
			})
		},
	)
	if !started {
		return diagnosticToolOperation.busy()
	}
	return nil
}
