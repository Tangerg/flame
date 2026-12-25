package terminal

import (
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	commandCategorySessions     = "Sessions"
	commandCategoryConversation = "Conversation"
	commandCategoryComposer     = "Composer"
	commandCategoryAgent        = "Agent"
	commandCategoryFiles        = "Files"
	commandCategoryModels       = "Models"
	commandCategorySkills       = "Skills"
	commandCategoryMCP          = "MCP servers"
	commandCategoryPlugins      = "Plugins"
	commandCategoryApplication  = "Application"
)

// builtinCommands reads and changes files in the workspace that root names.
func builtinCommands(root func(*app) string) []localCommand {
	return slices.Concat(
		commandGroup(commandCategorySessions,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "new", Title: "Start a new session"}, Available: availableToLeave, Run: func(a *app, _ string) error { a.lifecycle.NewSession(); return nil }},
			localCommand{Shortcut: showSessions, Descriptor: extensions.CommandDescriptor{Name: "sessions", Title: "Find and open a session", Aliases: []string{"resume"}}, Run: func(a *app, _ string) error { a.sessions.showCatalog(nil); return nil }},
			localCommand{Shortcut: showDashboard, Descriptor: extensions.CommandDescriptor{Name: "dashboard", Title: "See all agents, answer or start one"}, Run: func(a *app, _ string) error { a.showDashboard(); return nil }},
			localCommand{Shortcut: showTimeline, Descriptor: extensions.CommandDescriptor{Name: "timeline", Title: "Browse this session prompt by prompt"}, Run: func(a *app, _ string) error { a.ShowTimeline(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "rename", Title: "Rename this session", Arguments: extensions.Optional("[title]")}, Run: func(a *app, title string) error {
				a.sessions.rename(a.lifecycle.state.current, title)
				return nil
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "fork", Title: "Continue in a copy of this session", Arguments: extensions.Optional("[title]")}, Available: availableWithoutActiveRun, Run: func(a *app, title string) error { a.lifecycle.ForkSession(title); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "rollback", Title: "Go back to before an earlier prompt", Aliases: []string{"rewind"}, Arguments: extensions.Optional("[run-id|all] [history|files|both]")}, Available: availableForRollback, Run: func(a *app, argument string) error { return a.rollBack(argument) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "workspace", Title: "Start a session in another workspace", Arguments: extensions.Optional("[path]")}, Available: availableToLeave, Run: func(a *app, path string) error { return a.lifecycle.chooseWorkspace(path) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "relocate", Title: "Move this session to another workspace", Arguments: extensions.Required("<path>")}, Available: availableForRelocation, Run: func(a *app, path string) error { return a.lifecycle.RelocateSession(path) }},
		),
		commandGroup(commandCategoryConversation,
			localCommand{Shortcut: jumpTurn, Descriptor: extensions.CommandDescriptor{Name: "jump", Title: "Jump to an earlier prompt"}, Run: func(a *app, _ string) error { a.showTurns(); return nil }},
			localCommand{Shortcut: searchTranscript, Descriptor: extensions.CommandDescriptor{Name: "find", Title: "Find text in the conversation", Arguments: extensions.Optional("[text]")}, Run: func(a *app, query string) error { a.search.find(query); return nil }},
			localCommand{Shortcut: nextMatch, Descriptor: extensions.CommandDescriptor{Name: "next", Title: "Go to the next match"}, Run: func(a *app, _ string) error { a.search.step(1); return nil }},
			localCommand{Shortcut: previousMatch, Descriptor: extensions.CommandDescriptor{Name: "previous", Title: "Go to the previous match", Aliases: []string{"prev"}}, Run: func(a *app, _ string) error { a.search.step(-1); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "copy-last", Title: "Copy the last reply"}, Run: func(a *app, _ string) error { return a.copyLastAssistant(a.lifecycle.state.current.Key(), a.status) }},
			localCommand{Shortcut: openReader, Descriptor: extensions.CommandDescriptor{Name: "view", Title: "Read the selected entry in full"}, Available: availableWithReadableSelection, Run: func(a *app, _ string) error { a.OpenReader(); return nil }},
			localCommand{Shortcut: toggleDetails, Descriptor: extensions.CommandDescriptor{Name: "details", Title: "Expand or collapse all tool output"}, Run: func(a *app, _ string) error { a.ToggleToolDetails(); return nil }},
			localCommand{Shortcut: showPlan, Descriptor: extensions.CommandDescriptor{Name: "view-plan", Title: "Read the plan of this session", Aliases: []string{"show-plan", "plan-view"}}, Run: func(a *app, _ string) error { a.showPlan(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "shells", Title: "Follow the output of background commands"}, Run: func(a *app, _ string) error { a.showShells(); return nil }},
			localCommand{Shortcut: manageQueue, Descriptor: extensions.CommandDescriptor{Name: "queue", Title: "Edit the messages waiting to be sent"}, Run: func(a *app, _ string) error { a.queueEditor.ShowQueue(); return nil }},
			localCommand{Shortcut: toggleSidebar, Descriptor: extensions.CommandDescriptor{Name: "sidebar", Title: "Show or hide recent prompts and changes"}, Run: func(a *app, _ string) error { a.toggleSidebar(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "clear", Title: "Clear the screen and keep the session"}, Available: availableWithoutActiveRun, Run: func(a *app, _ string) error { a.Clear(); return nil }},
		),
		commandGroup(commandCategoryComposer,
			localCommand{Shortcut: promptHistory, Descriptor: extensions.CommandDescriptor{Name: "history", Title: "Search earlier prompts"}, Run: func(a *app, _ string) error { a.showPromptHistory(); return nil }},
			localCommand{Shortcut: attachFile, Descriptor: extensions.CommandDescriptor{Name: "attach", Title: "Attach a local file", Arguments: extensions.Optional("[path]")}, Run: func(a *app, path string) error { return a.attachFile(path) }},
			localCommand{Shortcut: manageAttachments, Descriptor: extensions.CommandDescriptor{Name: "attachments", Title: "See or remove attached files", Aliases: []string{"files"}}, Run: func(a *app, _ string) error { return a.showAttachments() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "detach", Title: "Remove an attachment", Arguments: extensions.Required("<name|number|all>")}, Run: func(a *app, value string) error { return a.composer.removeAttachment(value) }},
			localCommand{Shortcut: stashPrompt, Descriptor: extensions.CommandDescriptor{Name: "stash", Title: "Put the draft aside"}, Available: availableWithDraft, Run: func(a *app, _ string) error { return a.composer.stashPrompt() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "stashes", Title: "Restore or delete a stashed draft"}, Run: func(a *app, _ string) error { a.showPromptStashes(); return nil }},
			localCommand{Shortcut: editPrompt, Descriptor: extensions.CommandDescriptor{Name: "editor", Title: "Edit the draft in your editor"}, Available: availableWithoutActiveRun, Run: func(a *app, _ string) error { return a.composer.editExternally() }},
			localCommand{Shortcut: toggleMultiline, Descriptor: extensions.CommandDescriptor{Name: "multiline", Aliases: []string{"ml"}, Title: "Swap the keys for send and newline"}, Run: func(a *app, _ string) error { a.toggleMultiline(); return nil }},
			localCommand{Shortcut: voiceInput, Descriptor: extensions.CommandDescriptor{Name: "voice", Title: "Dictate text into the draft"}, Run: func(a *app, _ string) error { return a.startVoice() }},
		),
		commandGroup(commandCategoryAgent,
			localCommand{Shortcut: chooseModel, Descriptor: extensions.CommandDescriptor{Name: "model", Title: "Choose the model of this session"}, Run: func(a *app, _ string) error { a.screens.options.ChooseModel(); return nil }},
			localCommand{Shortcut: approvalMode, Descriptor: extensions.CommandDescriptor{Name: "approval", Title: "Choose what needs your approval", Aliases: []string{"mode", "permissions", "permission"}, Arguments: extensions.Optional("[mode]")}, Run: func(a *app, name string) error { return a.screens.approvals.ChooseApprovalMode(name) }},
			localCommand{StagesDraft: true, Descriptor: extensions.CommandDescriptor{Name: "plan", Title: "Let the agent plan without changing anything", Arguments: extensions.Optional("[task]")}, Available: requiresRuntimeFeature(protocol.FeaturePlan), Run: (*app).enterPlan},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "auto", Title: "Switch between Auto-review and Safe"}, Run: func(a *app, _ string) error {
				return a.screens.approvals.toggleApprovalMode(protocol.ApprovalModeAuto)
			}},
			localCommand{Shortcut: alwaysApprove, Descriptor: extensions.CommandDescriptor{Name: string(alwaysApprove), Title: "Switch between YOLO and Safe"}, Run: func(a *app, _ string) error {
				return a.screens.approvals.toggleApprovalMode(protocol.ApprovalModeYolo)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "rules", Title: "See or forget remembered approvals", Arguments: extensions.Optional("[rule-id]")}, Run: func(a *app, id string) error { return a.screens.approvals.ShowRules(id) }},
			localCommand{StagesDraft: true, Shortcut: steerPrompt, Descriptor: extensions.CommandDescriptor{Name: "steer", Title: "Add an instruction to the current run", Arguments: extensions.Required("<instruction>")}, Available: availableWithSteer, Run: func(a *app, instruction string) error { return a.steering.steerRun(instruction) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal", Title: "See the goal of this session"}, Available: requiresRuntimeFeature(protocol.FeatureGoals), Run: func(a *app, _ string) error { a.screens.goals.ShowGoal(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-start", Title: "Give the agent a goal to pursue on its own", Arguments: extensions.Required("<objective>")}, Available: availableForGoalStart, Run: func(a *app, objective string) error { return a.screens.goals.StartGoal(objective) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-update", Title: "Change the goal", Arguments: extensions.Required("<objective>")}, Available: availableForGoal(func(can protocol.GoalActions) bool { return can.Revise }), Run: func(a *app, objective string) error { return a.screens.goals.UpdateGoal(objective) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-stop", Title: "Stop the goal for now"}, Available: availableForGoal(func(can protocol.GoalActions) bool { return can.Stop }), Run: func(a *app, _ string) error { return a.screens.goals.StopGoal() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-resume", Title: "Resume the goal"}, Available: availableForGoal(func(can protocol.GoalActions) bool { return can.Resume }), Run: func(a *app, _ string) error { return a.screens.goals.ResumeGoal() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-clear", Title: "Clear the goal"}, Available: availableForGoal(func(can protocol.GoalActions) bool { return can.Clear }), Run: func(a *app, _ string) error { return a.screens.goals.ClearGoal() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "agent-docs", Title: "See which AGENTS.md files apply"}, Run: func(a *app, _ string) error { a.screens.authoringContext.ShowAgentDocuments(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "status", Title: "See errors, model and approvals"}, Run: func(a *app, _ string) error {
				a.screens.options.ShowRuntimeStatus(a.runs.conversation().Outcome())
				return nil
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "usage", Title: "See tokens and cost", Arguments: extensions.Optional("[days|all]")}, Run: func(a *app, days string) error { return a.screens.usage.ShowUsage(a.lifecycle.state.current.ID, days) }},
		),
		workspaceCommands(root),
		commandGroup(commandCategoryModels,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "models", Title: "See what each model can do and costs"}, Run: func(a *app, _ string) error { a.screens.options.ShowModels(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "roles", Title: "See the utility and embedding models"}, Run: func(a *app, _ string) error { a.screens.modelConfig.ShowModelRoles(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "utility", Title: "Choose the utility model", Arguments: extensions.Required("<provider/model|default>")}, Run: func(a *app, target string) error {
				return a.screens.modelConfig.SetModelRole(models.UtilityRole, target)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "embedding", Title: "Choose the embedding model", Arguments: extensions.Required("<provider/model|off>")}, Run: func(a *app, target string) error {
				return a.screens.modelConfig.SetModelRole(models.EmbeddingRole, target)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "provider-test", Title: "Check the connection to a provider", Arguments: extensions.Required("<provider>")}, Run: func(a *app, provider string) error { return a.screens.modelConfig.TestConfiguredProvider(provider) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "provider-config", Title: "Set the address and key of a provider", Arguments: extensions.Required("<provider>")}, Run: func(a *app, provider string) error { return a.screens.modelConfig.ConfigureProvider(provider) }},
		),
		commandGroup(commandCategorySkills,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skills", Title: "See the available skills", Arguments: extensions.Optional("[name]")}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, name string) error { a.screens.skills.ShowDiscoveredSkills(name); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-proposals", Title: "Review proposed skills"}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, _ string) error { a.screens.skills.ShowSkillProposals(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-approve", Title: "Approve a proposed skill", Arguments: extensions.Required("<proposal>")}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, identity string) error {
				return a.screens.skills.PrepareSkillProposalDecision(identity, approveSkillProposal)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-reject", Title: "Reject a proposed skill", Arguments: extensions.Required("<proposal>")}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, identity string) error {
				return a.screens.skills.PrepareSkillProposalDecision(identity, rejectSkillProposal)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-archive", Title: "Archive a skill", Arguments: extensions.Required("<name>")}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, name string) error { return a.screens.skills.ArchiveSkill(name) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-restore", Title: "Restore an archived skill", Arguments: extensions.Required("<name>")}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, name string) error { return a.screens.skills.RestoreSkill(name) }},
		),
		commandGroup(commandCategoryMCP,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-tools", Title: "See the tools of the MCP servers", Arguments: extensions.Optional("[server]")}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { a.screens.mcp.ShowMCPTools(server); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-tool", Title: "Enable, disable, allow or deny an MCP tool", Arguments: extensions.Required("<server> <tool> <enable|disable|allow|deny>")}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, args string) error { return a.screens.mcp.ConfigureMCPTool(args) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-create", Title: "Add an MCP server"}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, _ string) error { return a.screens.mcp.OpenMCPCreateForm() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-edit", Title: "Change an MCP server", Arguments: extensions.Required("<server>")}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.EditMCPServer(server) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-probe", Title: "Try an MCP server without adding it"}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, _ string) error { return a.screens.mcp.OpenMCPProbeForm() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-delete", Title: "Delete an MCP server", Arguments: extensions.Required("<server>")}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.PrepareDeleteMCPServer(server) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-reconnect", Title: "Reconnect an MCP server", Arguments: extensions.Required("<server>")}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.ReconnectMCPServer(server) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: mcpAuthorizationCommand, Title: "Sign in to an MCP server", Arguments: extensions.Required("<server>")}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.AuthorizeMCPServer(server) }},
		),
		commandGroup(commandCategoryPlugins,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "plugins", Title: "See the installed plugins", Arguments: extensions.Optional("[check <command-id>]")}, Run: func(a *app, args string) error {
				if args != "" {
					return a.screens.plugins.checkCommand(args)
				}
				a.screens.plugins.ShowPlugins(a.extensions, a.runtime.SupportsFeature(protocol.FeaturePlugins))
				return nil
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "reload", Title: "Reload a local extension and what needs it", Arguments: extensions.Required("<extension>")}, Run: func(a *app, id string) error { a.extensions.ReloadPlugin(id); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "unload", Title: "Unload a local extension and what needs it", Arguments: extensions.Required("<extension>")}, Run: func(a *app, id string) error { a.extensions.UnloadPlugin(id); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "hooks-trust", Title: "Trust the hooks of this project"}, Run: func(a *app, _ string) error { return a.screens.hooks.PrepareHookTrust(true) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "hooks-revoke", Title: "Stop trusting the hooks of this project"}, Run: func(a *app, _ string) error { return a.screens.hooks.PrepareHookTrust(false) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "tools", Title: "See the read-only diagnostic tools"}, Run: func(a *app, _ string) error { a.screens.diagnosticTools.ShowDiagnosticTools(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "tool-invoke", Title: "Run a diagnostic tool", Arguments: extensions.Required("<name> [json-object]")}, Run: func(a *app, argument string) error { return a.screens.diagnosticTools.InvokeDiagnosticTool(argument) }},
		),
		commandGroup(commandCategoryApplication,
			localCommand{Shortcut: commandPalette, Descriptor: extensions.CommandDescriptor{Name: paletteCommand, Title: "Show all commands"}, Run: func(a *app, _ string) error { a.showCommandPalette(); return nil }},
			localCommand{Shortcut: showShortcuts, Descriptor: extensions.CommandDescriptor{Name: "shortcuts", Title: "Show all keyboard shortcuts"}, Run: func(a *app, _ string) error { a.ShowShortcuts(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "vim-mode", Title: "Turn Vim keys for reading on or off"}, Run: func(a *app, _ string) error { a.toggleVimMode(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "quit", Title: "Leave Flame", Aliases: []string{"exit"}}, Run: func(a *app, _ string) error { a.loop.Quit(); return nil }},
		),
	)
}

func currentWorkspacePath(a *app) string { return a.lifecycle.state.current.Workspace.Path }

func workspaceCommands(root func(*app) string) []localCommand {
	return commandGroup(commandCategoryFiles,
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "changes", Title: "See the changed files"}, Available: requiresRuntimeFeature(protocol.FeatureGit), Run: func(a *app, _ string) error { a.screens.inspection.ShowWorkspaceChanges(root(a)); return nil }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "diff", Title: "Read the changes as a diff", Arguments: extensions.Optional("[--base] [--raw] [--limit N] [path]")}, Available: requiresRuntimeFeature(protocol.FeatureGit), Run: func(a *app, argument string) error { return a.screens.inspection.ShowWorkspaceDiff(root(a), argument) }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "browse", Title: "Browse files", Arguments: extensions.Optional("[--recursive] [--ignored] [--glob PATTERN] [path]")}, Run: func(a *app, argument string) error { return a.screens.inspection.BrowseWorkspace(root(a), argument) }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "read", Title: "Read a file", Arguments: extensions.Required("<path>[:line]")}, Run: func(a *app, argument string) error { return a.screens.inspection.ReadWorkspaceFile(root(a), argument) }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "grep", Title: "Find text in files", Arguments: extensions.Required("[--path PATH] <text>")}, Run: func(a *app, argument string) error { return a.screens.inspection.SearchWorkspace(root(a), argument) }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "workspaces", Title: "See all known workspaces"}, Run: func(a *app, _ string) error { a.screens.inspection.ShowWorkspaces(); return nil }},
	)
}

func availableForGoalStart(a *app) extensions.CommandAvailability {
	if unavailable := availableWithoutActiveRun(a); !unavailable.Enabled() {
		return unavailable
	}
	return availableWithRuntimeFeature(a, protocol.FeatureGoals)
}

func availableForGoal(allowed func(protocol.GoalActions) bool) func(*app) extensions.CommandAvailability {
	return func(a *app) extensions.CommandAvailability {
		if unavailable := availableWithRuntimeFeature(a, protocol.FeatureGoals); !unavailable.Enabled() {
			return unavailable
		}
		switch goal := a.screens.goals.shown(); {
		case goal == nil:
			return extensions.CommandUnavailable(errNoGoal.Error())
		case !allowed(goal.Actions):
			return extensions.CommandUnavailable("the goal is " + string(goal.Status))
		}
		return extensions.CommandAvailable()
	}
}

func availableForRelocation(a *app) extensions.CommandAvailability {
	if unavailable := availableWithoutActiveRun(a); !unavailable.Enabled() {
		return unavailable
	}
	return availableWithRuntimeFeature(a, protocol.FeatureRelocate)
}

func availableForRollback(a *app) extensions.CommandAvailability {
	if unavailable := availableWithoutActiveRun(a); !unavailable.Enabled() {
		return unavailable
	}
	present, err := a.pendingDraft()
	if err != nil {
		return extensions.CommandUnavailable(err.Error())
	}
	if present {
		return extensions.CommandUnavailable("stash or detach the current draft before rolling back")
	}
	return extensions.CommandAvailable()
}

func availableWithSteer(a *app) extensions.CommandAvailability {
	if a.runs.conversation().SteerCondition() == "" {
		return extensions.CommandUnavailable("nothing is running")
	}
	return extensions.CommandAvailable()
}

func commandGroup(category string, commands ...localCommand) []localCommand {
	for index := range commands {
		commands[index].Descriptor.Category = category
	}
	return commands
}

func availableWithoutActiveRun(a *app) extensions.CommandAvailability {
	if a.runs.blocksAdmission() {
		return extensions.CommandUnavailable(errRunFirst.Error())
	}
	return extensions.CommandAvailable()
}

// availableToLeave asks for a session whose Run can go on without this terminal.
func availableToLeave(a *app) extensions.CommandAvailability {
	if err := a.runs.detachBlocker(); err != nil {
		return extensions.CommandUnavailable(err.Error())
	}
	return extensions.CommandAvailable()
}

func availableWithReadableSelection(a *app) extensions.CommandAvailability {
	t := a.transcript
	if t.entries[t.selectedID()].readerTarget(t.readerWidth(), readerRendered) == nil {
		return extensions.CommandUnavailable("select an entry of the conversation first")
	}
	return extensions.CommandAvailable()
}

func availableWithDraft(a *app) extensions.CommandAvailability {
	present, err := a.pendingDraft()
	if err != nil {
		return extensions.CommandUnavailable(err.Error())
	}
	if !present {
		return extensions.CommandUnavailable("the composer is empty")
	}
	return extensions.CommandAvailable()
}

func (a *app) Clear() {
	a.runs.clearPresentation()
	a.transcript.Reset()
	a.activity.Reset()
	a.status.Reset()
	a.status.note("cleared")
}

func (a *app) toggleVimMode() {
	a.settings.UI.VimMode = !a.settings.UI.VimMode
	a.transcript.keys = transcriptKeys(a.settings.UI.VimMode)
	if a.settings.UI.VimMode {
		a.status.tell("Vim mode on · Tab to read · i to type")
	} else {
		a.status.tell("Vim mode off")
	}
}

func (a *app) ToggleToolDetails() {
	a.status.tell(a.transcript.ToggleDetails())
}
