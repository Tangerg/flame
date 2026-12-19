package terminal

import (
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	commandCategoryApplication = "Application"
	commandCategoryTranscript  = "Transcript"
	commandCategorySessions    = "Sessions"
	commandCategoryComposer    = "Composer"
	commandCategoryRuntime     = "Runtime"
	commandCategoryContext     = "Context"
	commandCategoryConnections = "Connections"
	commandCategoryWorkspace   = "Workspace"
	commandCategoryExtensions  = "Extensions"
)

func builtinCommands() []localCommand {
	return slices.Concat(
		commandGroup(commandCategorySessions,
			localCommand{Shortcut: showDashboard, Descriptor: extensions.CommandDescriptor{Name: "dashboard", Title: "dispatch agents, reply or open a session"}, Run: func(a *app, _ string) error { a.showDashboard(); return nil }},
			localCommand{Shortcut: showSessions, Descriptor: extensions.CommandDescriptor{Name: "sessions", Title: "search and switch sessions", Aliases: []string{"resume"}}, Run: func(a *app, _ string) error { a.sessions.showCatalog(nil); return nil }},
			localCommand{Shortcut: showTimeline, Descriptor: extensions.CommandDescriptor{Name: "timeline", Title: "browse runs and live subagents in the current session"}, Run: func(a *app, _ string) error { a.ShowTimeline(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "new", Title: "start a new session"}, Available: availableWithoutActiveRun, Run: func(a *app, _ string) error { a.lifecycle.NewSession(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "workspace", Title: "start a session in a recent or specified workspace", Arguments: extensions.OptionalArguments}, Available: availableWithoutActiveRun, Run: func(a *app, path string) error { return a.lifecycle.chooseWorkspace(path) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "relocate", Title: "move the current session to another workspace", Arguments: extensions.RequiredArguments}, Available: availableForRelocation, Run: func(a *app, path string) error { return a.lifecycle.RelocateSession(path) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "rename", Title: "rename the current session", Arguments: extensions.RequiredArguments}, Available: availableWithoutActiveRun, Run: func(a *app, title string) error { a.lifecycle.RenameSession(title); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "fork", Title: "fork the complete current session", Arguments: extensions.OptionalArguments}, Available: availableWithoutActiveRun, Run: func(a *app, title string) error { a.lifecycle.ForkSession(title); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "rollback", Title: "rewind history, files, or both to a run boundary", Arguments: extensions.RequiredArguments}, Available: availableForRollback, Run: func(a *app, argument string) error { return a.lifecycle.prepareSessionRollback(argument) }},
		),
		commandGroup(commandCategoryTranscript,
			localCommand{Shortcut: jumpTurn, Descriptor: extensions.CommandDescriptor{Name: "jump", Title: "find and jump to a recent user turn"}, Run: func(a *app, _ string) error { a.showTurns(); return nil }},
			localCommand{Shortcut: showPlan, Descriptor: extensions.CommandDescriptor{Name: "view-plan", Title: "read the complete session plan", Aliases: []string{"show-plan", "plan-view"}}, Run: func(a *app, _ string) error { a.showPlan(); return nil }},
			localCommand{Shortcut: toggleSidebar, Descriptor: extensions.CommandDescriptor{Name: "sidebar", Title: "toggle recent turns and workspace changes on wide terminals"}, Run: func(a *app, _ string) error { a.toggleSidebar(); return nil }},
			localCommand{Shortcut: commandPalette, Descriptor: extensions.CommandDescriptor{Name: "help", Title: "show commands available in this session"}, Run: func(a *app, _ string) error { a.showCommandPalette(); return nil }},
			localCommand{Shortcut: showShortcuts, Descriptor: extensions.CommandDescriptor{Name: "shortcuts", Title: "show all keyboard shortcuts"}, Run: func(a *app, _ string) error { a.ShowShortcuts(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "vim-mode", Title: "toggle Vim navigation in the transcript"}, Run: func(a *app, _ string) error { a.toggleVimMode(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "clear", Title: "release the live transcript"}, Available: availableWithoutActiveRun, Run: func(a *app, _ string) error { a.Clear(); return nil }},
			localCommand{Shortcut: searchTranscript, Descriptor: extensions.CommandDescriptor{Name: "find", Title: "find text in the live transcript", Arguments: extensions.RequiredArguments}, Run: func(a *app, query string) error { a.search.find(query); return nil }},
			localCommand{Shortcut: nextMatch, Descriptor: extensions.CommandDescriptor{Name: "next", Title: "step to the next search match"}, Run: func(a *app, _ string) error { a.search.step(1); return nil }},
			localCommand{Shortcut: previousMatch, Descriptor: extensions.CommandDescriptor{Name: "previous", Title: "step to the previous search match", Aliases: []string{"prev"}}, Run: func(a *app, _ string) error { a.search.step(-1); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "retry-input", Title: "retry a saved input by its original command ID", Arguments: extensions.RequiredArguments}, Run: func(a *app, key string) error { return a.retryInput(key) }},
			localCommand{Shortcut: manageQueue, Descriptor: extensions.CommandDescriptor{Name: "queue", Title: "manage follow-ups waiting behind the current run"}, Run: func(a *app, _ string) error { a.queueEditor.ShowQueue(); return nil }},
			localCommand{Shortcut: toggleDetails, Descriptor: extensions.CommandDescriptor{Name: "details", Title: "expand or collapse tool output and diffs"}, Run: func(a *app, _ string) error { a.ToggleToolDetails(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "view", Title: "open the selected transcript entry in the full reader"}, Available: availableWithReadableSelection, Run: func(a *app, _ string) error { a.OpenReader(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "shells", Title: "follow background and retained shell logs in this session"}, Run: func(a *app, _ string) error { a.showShells(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "copy-last", Title: "copy the latest durable assistant response"}, Run: func(a *app, _ string) error { return a.copyLastAssistant(a.lifecycle.state.current.ID, a.message) }},
		),
		commandGroup(commandCategoryComposer,
			localCommand{Shortcut: toggleMultiline, Descriptor: extensions.CommandDescriptor{Name: "multiline", Aliases: []string{"ml"}, Title: "swap send and newline in the main composer"}, Run: func(a *app, _ string) error { a.toggleMultiline(); return nil }},
			localCommand{Shortcut: voiceInput, Descriptor: extensions.CommandDescriptor{Name: "voice", Title: "dictate text into the draft"}, Run: func(a *app, _ string) error { return a.startVoice() }},
			localCommand{Shortcut: promptHistory, Descriptor: extensions.CommandDescriptor{Name: "history", Title: "search previous prompts"}, Run: func(a *app, _ string) error { a.showPromptHistory(); return nil }},
			localCommand{Shortcut: attachFile, Descriptor: extensions.CommandDescriptor{Name: "attach", Title: "select a local file or enter its path", Arguments: extensions.OptionalArguments}, Run: func(a *app, path string) error { return a.attachFile(path) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "detach", Title: "remove an attachment by name, number, or all", Arguments: extensions.RequiredArguments}, Run: func(a *app, value string) error { return a.composer.removeAttachment(value) }},
			localCommand{Shortcut: manageAttachments, Descriptor: extensions.CommandDescriptor{Name: "attachments", Title: "inspect or remove files from the draft", Aliases: []string{"files"}}, Run: func(a *app, _ string) error { return a.showAttachments() }},
			localCommand{Shortcut: stashPrompt, Descriptor: extensions.CommandDescriptor{Name: "stash", Title: "stash the current prompt and clear the composer"}, Available: availableWithDraft, Run: func(a *app, _ string) error { return a.composer.stashPrompt() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "stashes", Title: "search saved drafts and restore a copy"}, Run: func(a *app, _ string) error { a.showPromptStashes(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "stash-apply", Title: "apply a prompt stash by id or unique prefix", Arguments: extensions.RequiredArguments}, Available: availableWithEmptyDraft, Run: func(a *app, id string) error { return a.composer.applyPromptStash(id) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "stash-delete", Title: "delete a prompt stash by id or unique prefix", Arguments: extensions.RequiredArguments}, Run: func(a *app, id string) error { return a.composer.deletePromptStash(id) }},
			localCommand{Shortcut: editPrompt, Descriptor: extensions.CommandDescriptor{Name: "editor", Title: "edit the current prompt in the configured external editor"}, Available: availableWithoutActiveRun, Run: func(a *app, _ string) error { return a.composer.editExternally() }},
		),
		commandGroup(commandCategoryRuntime,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "tools", Title: "inspect direct read-only diagnostic tools"}, Run: func(a *app, _ string) error { a.screens.diagnosticTools.ShowDiagnosticTools(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "tool-invoke", Title: "invoke a direct read-only diagnostic tool", Arguments: extensions.RequiredArguments}, Run: func(a *app, argument string) error { return a.screens.diagnosticTools.InvokeDiagnosticTool(argument) }},
			localCommand{Shortcut: chooseModel, Descriptor: extensions.CommandDescriptor{Name: "model", Title: "choose the current session model"}, Run: func(a *app, _ string) error { a.screens.options.ChooseModel(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "models", Title: "inspect runtime model capabilities and pricing"}, Run: func(a *app, _ string) error { a.screens.options.ShowModels(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "usage", Title: "inspect session and runtime usage", Arguments: extensions.OptionalArguments}, Run: func(a *app, days string) error { return a.screens.usage.ShowUsage(a.lifecycle.state.current.ID, days) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "roles", Title: "inspect utility and embedding model roles"}, Run: func(a *app, _ string) error { a.screens.modelConfig.ShowModelRoles(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "utility", Title: "set the utility model role", Arguments: extensions.RequiredArguments}, Run: func(a *app, target string) error {
				return a.screens.modelConfig.SetModelRole(models.UtilityRole, target)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "embedding", Title: "set the embedding model role", Arguments: extensions.RequiredArguments}, Run: func(a *app, target string) error {
				return a.screens.modelConfig.SetModelRole(models.EmbeddingRole, target)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "provider-test", Title: "test a configured provider", Arguments: extensions.RequiredArguments}, Run: func(a *app, provider string) error { return a.screens.modelConfig.TestConfiguredProvider(provider) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "provider-config", Title: "configure provider endpoint and credentials", Arguments: extensions.RequiredArguments}, Run: func(a *app, provider string) error { return a.screens.modelConfig.ConfigureProvider(provider) }},
			localCommand{Shortcut: approvalMode, Descriptor: extensions.CommandDescriptor{Name: "approval", Title: "change the Runtime default or switch session Plan mode", Aliases: []string{"mode", "permissions", "permission"}, Arguments: extensions.OptionalArguments}, Run: func(a *app, name string) error { return a.screens.approvals.ChooseApprovalMode(name) }},
			localCommand{StagesDraft: true, Descriptor: extensions.CommandDescriptor{Name: "plan", Title: "enter read-only Plan for this session and optionally send a task", Arguments: extensions.OptionalArguments}, Available: requiresRuntimeFeature(protocol.FeaturePlan), Run: (*app).enterPlan},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "auto", Title: "switch the Runtime default to Auto-review or back to Safe"}, Run: func(a *app, _ string) error {
				return a.screens.approvals.toggleApprovalMode(protocol.ApprovalModeAuto)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: string(alwaysApprove), Title: "switch the Runtime default to YOLO or back to Safe"}, Run: func(a *app, _ string) error {
				return a.screens.approvals.toggleApprovalMode(protocol.ApprovalModeYolo)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "status", Title: "inspect the latest failure, model, approvals and runtime"}, Run: func(a *app, _ string) error {
				a.screens.options.ShowRuntimeStatus(a.runs.conversation().Outcome())
				return nil
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "rules", Title: "show remembered approval rules"}, Run: func(a *app, _ string) error { a.screens.approvals.ShowApprovalRules(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "rule-delete", Title: "forget a remembered approval rule", Arguments: extensions.OptionalArguments}, Run: func(a *app, id string) error { return a.screens.approvals.PrepareDeleteApprovalRule(id) }},
			localCommand{StagesDraft: true, Shortcut: steerPrompt, Descriptor: extensions.CommandDescriptor{Name: "steer", Title: "inject an instruction into the observed run segment", Arguments: extensions.RequiredArguments}, Available: availableWithRunningSegment, Run: func(a *app, instruction string) error { return a.steering.steerRun(instruction) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal", Title: "inspect the current autonomous session goal"}, Available: requiresRuntimeFeature(protocol.FeatureGoals), Run: func(a *app, _ string) error { a.screens.goals.ShowGoal(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-start", Title: "start autonomous pursuit for this session", Arguments: extensions.RequiredArguments}, Available: availableForGoalStart, Run: func(a *app, objective string) error { return a.screens.goals.StartGoal(objective) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-update", Title: "revise the current autonomous objective", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureGoals), Run: func(a *app, objective string) error { return a.screens.goals.UpdateGoal(objective) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-clear", Title: "clear autonomous pursuit for this session"}, Available: requiresRuntimeFeature(protocol.FeatureGoals), Run: func(a *app, _ string) error { return a.screens.goals.ClearGoal() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-stop", Title: "pause autonomous pursuit for this session"}, Available: requiresRuntimeFeature(protocol.FeatureGoals), Run: func(a *app, _ string) error { return a.screens.goals.StopGoal() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "goal-resume", Title: "resume autonomous pursuit for this session"}, Available: requiresRuntimeFeature(protocol.FeatureGoals), Run: func(a *app, _ string) error { return a.screens.goals.ResumeGoal() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "hooks-trust", Title: "trust reviewed project lifecycle hooks"}, Run: func(a *app, _ string) error { return a.screens.hooks.PrepareHookTrust(true) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "hooks-revoke", Title: "revoke project lifecycle hook trust"}, Run: func(a *app, _ string) error { return a.screens.hooks.PrepareHookTrust(false) }},
		),
		commandGroup(commandCategoryContext,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "agent-docs", Title: "inspect applicable AGENTS.md documents"}, Run: func(a *app, _ string) error { a.screens.authoringContext.ShowAgentDocuments(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skills", Title: "inspect available skills or one named skill", Arguments: extensions.OptionalArguments}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, name string) error { a.screens.skills.ShowDiscoveredSkills(name); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-proposals", Title: "review pending immutable Skill proposals"}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, _ string) error { a.screens.skills.ShowSkillProposals(); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-archive", Title: "archive one managed Skill", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, name string) error { return a.screens.skills.ArchiveSkill(name) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-restore", Title: "restore one archived managed Skill", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, name string) error { return a.screens.skills.RestoreSkill(name) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-approve", Title: "approve an exact pending Skill proposal", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, identity string) error {
				return a.screens.skills.PrepareSkillProposalDecision(identity, approveSkillProposal)
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "skill-reject", Title: "reject an exact pending Skill proposal", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureSkills), Run: func(a *app, identity string) error {
				return a.screens.skills.PrepareSkillProposalDecision(identity, rejectSkillProposal)
			}},
		),
		commandGroup(commandCategoryConnections,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-tool", Title: "set one MCP tool's exposure or standing decision", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, args string) error { return a.screens.mcp.ConfigureMCPTool(args) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-tools", Title: "inspect MCP tools, optionally for one server", Arguments: extensions.OptionalArguments}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { a.screens.mcp.ShowMCPTools(server); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-create", Title: "configure a new MCP server"}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, _ string) error { return a.screens.mcp.OpenMCPCreateForm() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-edit", Title: "update an MCP server", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.EditMCPServer(server) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-probe", Title: "test an unpersisted MCP candidate"}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, _ string) error { return a.screens.mcp.OpenMCPProbeForm() }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-delete", Title: "delete an MCP server", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.PrepareDeleteMCPServer(server) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "mcp-reconnect", Title: "request an asynchronous MCP reconnect", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.ReconnectMCPServer(server) }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: mcpAuthorizationCommand, Title: "start or recover MCP authorization", Arguments: extensions.RequiredArguments}, Available: requiresRuntimeFeature(protocol.FeatureMCP), Run: func(a *app, server string) error { return a.screens.mcp.AuthorizeMCPServer(server) }},
		),
		workspaceCommands(func(a *app) string { return a.lifecycle.state.current.Workspace.Path }),
		commandGroup(commandCategoryExtensions,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "plugins", Title: "inspect packages on the CLI and Runtime hosts"}, Run: func(a *app, _ string) error {
				a.screens.plugins.ShowPlugins(a.extensions, a.runtime.SupportsFeature(protocol.FeaturePlugins))
				return nil
			}},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "reload", Title: "reload a local command extension and its dependents", Arguments: extensions.RequiredArguments}, Run: func(a *app, id string) error { a.extensions.ReloadPlugin(id); return nil }},
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "unload", Title: "unload a local command extension and its dependents", Arguments: extensions.RequiredArguments}, Run: func(a *app, id string) error { a.extensions.UnloadPlugin(id); return nil }},
		),
		commandGroup(commandCategoryApplication,
			localCommand{Descriptor: extensions.CommandDescriptor{Name: "quit", Title: "leave flame", Aliases: []string{"exit"}}, Run: func(a *app, _ string) error { a.loop.Quit(); return nil }},
		),
	)
}

func workspaceCommands(root func(*app) string) []localCommand {
	return commandGroup(commandCategoryWorkspace,
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "workspaces", Title: "inspect runtime-known workspaces"}, Run: func(a *app, _ string) error { a.screens.inspection.ShowWorkspaces(); return nil }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "changes", Title: "inspect authoritative workspace changes"}, Available: requiresRuntimeFeature(protocol.FeatureGit), Run: func(a *app, _ string) error { a.screens.inspection.ShowWorkspaceChanges(root(a)); return nil }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "diff", Title: "inspect workspace changes; supports --base, --rows, and --limit", Arguments: extensions.OptionalArguments}, Available: requiresRuntimeFeature(protocol.FeatureGit), Run: func(a *app, argument string) error { return a.screens.inspection.ShowWorkspaceDiff(root(a), argument) }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "preview", Title: "preview a file; supports --lines", Arguments: extensions.RequiredArguments}, Run: func(a *app, argument string) error {
			return a.screens.inspection.PreviewWorkspaceFile(root(a), argument)
		}},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "grep", Title: "search files; supports --path, --limit and --scan-all", Arguments: extensions.RequiredArguments}, Run: func(a *app, argument string) error { return a.screens.inspection.SearchWorkspace(root(a), argument) }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "browse", Title: "browse files; supports --recursive, --ignored, and --glob", Arguments: extensions.OptionalArguments}, Run: func(a *app, argument string) error { return a.screens.inspection.BrowseWorkspace(root(a), argument) }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "read", Title: "read a file; supports --start, --end, and --max-bytes", Arguments: extensions.RequiredArguments}, Run: func(a *app, argument string) error { return a.screens.inspection.ReadWorkspaceFile(root(a), argument) }},
	)
}

func availableForGoalStart(a *app) extensions.CommandAvailability {
	if unavailable := availableWithoutActiveRun(a); !unavailable.Enabled() {
		return unavailable
	}
	return availableWithRuntimeFeature(a, protocol.FeatureGoals)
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

func availableWithRunningSegment(a *app) extensions.CommandAvailability {
	if a.runs.conversation().Phase() != conversation.Running || a.runs.conversation().RunID() == "" || a.runs.conversation().SegmentID() == "" {
		return extensions.CommandUnavailable("no observed run segment is executing")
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
		return extensions.CommandUnavailable("an active run owns this session")
	}
	return extensions.CommandAvailable()
}

func availableWithReadableSelection(a *app) extensions.CommandAvailability {
	t := a.transcript
	if t.entries[t.selectedID()].readerTarget(t.readerWidth(), readerRendered) == nil {
		return extensions.CommandUnavailable("select a readable transcript entry first")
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

func availableWithEmptyDraft(a *app) extensions.CommandAvailability {
	present, err := a.pendingDraft()
	if err != nil {
		return extensions.CommandUnavailable(err.Error())
	}
	if present {
		return extensions.CommandUnavailable("stash or clear the current draft first")
	}
	return extensions.CommandAvailable()
}

func (a *app) Clear() {
	if a.runs.observing() {
		a.status.doing = "the active run owns the transcript"
		return
	}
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
		a.message("Vim mode on · Tab to read · i to type")
	} else {
		a.message("Vim mode off")
	}
}

func (a *app) ToggleToolDetails() {
	a.message(a.transcript.ToggleDetails())
}
