package terminal

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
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
	called func(name string) bool
	tools  []protocol.Tool
	// notice says why there may be tools missing, and which command helps.
	notice string
	broken bool
}

func connectedTools(server protocol.MCPServer, tools []protocol.Tool) toolSource {
	source := toolSource{
		title: server.Name, called: func(name string) bool { return strings.EqualFold(server.Name, name) },
		tools: tools, broken: server.Problem != nil,
	}
	switch {
	case source.broken:
		remedy := "/mcp-reconnect " + server.Name + " tries again."
		if server.Problem.Recovery == protocol.RecoverReauthorize {
			remedy = "/" + mcpAuthorizationCommand + " " + server.Name + " signs in."
		}
		source.notice = didNotConnect(server.Name, server.Problem) + ".\n" + remedy
	case server.State == protocol.MCPServerDisabled:
		source.notice = server.Name + " is turned off."
	case server.State == protocol.MCPServerConnecting:
		source.notice = server.Name + " is still connecting."
	case server.State == protocol.MCPServerDisconnected:
		source.notice = server.Name + " is not connected.\n/mcp-reconnect " + server.Name + " connects it."
	case len(tools) == 0:
		source.notice = server.Name + " provides no tools."
	}
	return source
}

func pluginTools(plugin protocol.PluginInstallation, programs []protocol.BackendStatus, tools []protocol.Tool) toolSource {
	fault := pluginFault(plugin, programs)
	source := toolSource{
		title: plugin.Selected.Title, called: func(name string) bool { return pluginview.Called(plugin, name) },
		tools: tools, broken: plugin.Enabled && fault != "",
	}
	switch {
	case !plugin.Enabled:
		source.notice = plugin.Selected.Title + " is turned off."
	case source.broken:
		source.notice = plugin.Selected.Title + " provides no tools: " + fault + "."
	case len(tools) > 0:
	case slices.Contains(programs, protocol.BackendStatus{InstallationID: plugin.ID, State: protocol.BackendStarting}):
		source.notice = plugin.Selected.Title + " is still starting."
	default:
		source.notice = plugin.Selected.Title + " provides no tools."
	}
	return source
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
	programs, err := service.ListBackends(ctx)
	if err != nil {
		return nil, err
	}
	type provider struct {
		origin protocol.ToolOrigin
		id     string
	}
	provided := make(map[provider][]protocol.Tool)
	for _, tool := range tools {
		by := provider{tool.Identity.Origin, cmp.Or(tool.Identity.InstallationID, tool.Identity.Server)}
		provided[by] = append(provided[by], tool)
	}
	const builtIn = "Built in"
	sources := []toolSource{{
		title: builtIn, called: func(name string) bool { return strings.EqualFold(builtIn, name) },
		tools: provided[provider{origin: protocol.ToolBuiltin}],
	}}
	for _, plugin := range plugins {
		sources = append(sources, pluginTools(plugin, programs, provided[provider{protocol.ToolPlugin, plugin.ID}]))
	}
	for _, server := range servers {
		sources = append(sources, connectedTools(server, provided[provider{protocol.ToolMCP, server.Name}]))
	}
	slices.SortStableFunc(sources[1:], func(a, b toolSource) int { return strings.Compare(strings.ToLower(a.title), strings.ToLower(b.title)) })
	return sources, nil
}

func (t *toolScreens) ShowTools(argument string) {
	name := strings.TrimSpace(argument)
	subject := "the tools"
	if name != "" {
		subject = "the tools for " + name
	}
	workspaceID := t.session.current.Workspace.ID
	t.reader.show(&readerQuery{
		subject: subject, follows: followsTopic(protocol.TopicTools, protocol.TopicMCP, protocol.TopicPlugins, protocol.TopicBackends),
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
		if source.broken {
			failing = append(failing, toolSection{Style: toolSectionParagraph, Text: source.notice})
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
		if !source.called(name) {
			continue
		}
		title = source.title
		if source.notice != "" {
			sections = append(sections, toolSection{Style: toolSectionParagraph, Text: source.notice})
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
