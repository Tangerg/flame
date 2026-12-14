package terminal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
)

func (a *app) registerAgentCommands(d *agentDashboard) error {
	b := a.sessions
	actions := map[string]func(string) error{
		"help":    func(string) error { a.showAgentPalette(d); return nil },
		"history": func(string) error { return a.showAgentHistory(d) },
		"voice":   func(string) error { return a.dictateAgentPrompt(d) },
		"shortcuts": func(string) error {
			b.pane.focusOverview()
			d.help = true
			b.pane.Element().Invalidate()
			return nil
		},
		"new":       func(string) error { d.dispatchIn(d.workspace); return nil },
		"sessions":  func(string) error { b.pane.focusOverview(); b.pane.searchAgents(true); return nil },
		"workspace": func(argument string) error { return a.chooseAgentWorkspace(d, argument) },
		"usage":     func(argument string) error { return a.screens.usage.ShowUsage(d.target.sessionID, argument) },
		"vim-mode": func(string) error {
			a.toggleVimMode()
			d.vim = a.settings.UI.VimMode
			if d.vim {
				d.notice("Vim mode on · j/k move · i reply")
			} else {
				d.notice("Vim mode off")
			}
			return nil
		},
		"attach": func(path string) error {
			if path == "" {
				return a.chooseAgentAttachment(d)
			}
			return d.attachFile(path)
		},
		"detach": func(argument string) error {
			name, err := d.editor.detach(argument)
			if err != nil {
				return err
			}
			if name == "" {
				d.notice("removed all attachments")
			} else {
				d.notice("detached " + name)
			}
			return nil
		},
		"attachments": func(string) error {
			message, err := d.editor.message()
			if err != nil {
				return err
			}
			if len(message.Attachments) == 0 {
				return errors.New("the composer has no attachments")
			}
			a.reader.open(nil, paragraphDocument("Attachments", "Local files for this prompt", attachmentLines(message)))
			return nil
		},
	}
	commands := workspaceCommands(func(*app) string { return d.targetWorkspace() })
	for _, command := range builtinCommands() {
		switch command.Descriptor.Name {
		case "models", "roles":
			commands = append(commands, command)
			continue
		case "workspace":
			command.Descriptor.Aliases = []string{"cd"}
			command.Descriptor.Title = "choose a dispatch workspace or enter its path"
		case "attach":
			command.Descriptor.Title = "select a local file or enter its path"
			command.Descriptor.Arguments = extensions.OptionalArguments
		case "sessions":
			command.Descriptor.Title = "search the agent list"
		case "new":
			command.Descriptor.Title = "write a new task in the dispatch workspace"
		case "shortcuts":
			command.Descriptor.Title = "show dashboard shortcuts"
		}
		run := actions[command.Descriptor.Name]
		if run == nil {
			continue
		}
		command.Run = func(_ *app, argument string) error { return run(strings.TrimSpace(argument)) }
		command.Available = nil
		commands = append(commands, command)
	}
	commands = append(commands, commandGroup(commandCategorySessions,
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "pending", Title: "review unconfirmed new agents"}, Run: func(*app, string) error { d.reviewOpenings(); return nil }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "group", Title: "group agents by workspace or state"}, Run: func(*app, string) error { b.pane.toggleGrouping(); return nil }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "worktree", Title: "choose or create an isolated Git worktree"}, Available: requiresRuntimeFeature(protocol.FeatureGit), Run: func(*app, string) error { d.chooseWorktree(); return nil }},
	)...)
	commands = append(commands, a.selectedAgentCommands(d)...)
	for _, command := range commands {
		if err := d.commands.addLocal(command, a, d.notice); err != nil {
			return err
		}
	}
	d.runCommand = func(name, argument string, accept func()) {
		command, err := d.commands.invocation(name, argument, a)
		if err != nil {
			d.notice(err.Error())
			return
		}
		command.run(argument, accept)
	}
	return nil
}

func (a *app) selectedAgentCommands(d *agentDashboard) []localCommand {
	b := a.sessions
	selected := func() (conversation.Session, bool) {
		if !b.dashboardOpen() || b.pane.dashboard != d || d.target.sessionID == "" {
			return conversation.Session{}, false
		}
		session, ok := b.pane.picker.Filter().PresentedCurrent()
		return session, ok && session.ID == d.target.sessionID
	}
	actions := []struct {
		descriptor extensions.CommandDescriptor
		run        func(conversation.Session, string) error
	}{
		{extensions.CommandDescriptor{Name: "open", Title: "open the selected agent"}, func(session conversation.Session, _ string) error {
			b.pane.picker.Filter().Do(base.Activate)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "pin", Aliases: []string{"favorite"}, Title: "toggle the selected agent's favorite status"}, func(session conversation.Session, _ string) error {
			b.toggleSessionFavorite(session)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "rename", Title: "rename the selected agent", Arguments: extensions.RequiredArguments}, func(session conversation.Session, title string) error {
			title = strings.TrimSpace(title)
			b.updateSessionFromCenter(conversation.UpdateSession{SessionID: session.ID, Title: &title, ExpectedRevision: session.Revision}, "renaming session", nil)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "stop", Title: "confirm stopping the selected run"}, func(session conversation.Session, _ string) error {
			if session.Status != protocol.SessionStatusRunning || d.activeRunID == "" {
				return errors.New("the selected agent has no running turn to stop")
			}
			d.stopRun(session, d.activeRunID)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "delete", Title: "confirm deleting an idle agent"}, func(session conversation.Session, _ string) error {
			if session.Status != protocol.SessionStatusIdle {
				return errors.New("wait for the selected agent to become idle")
			}
			b.openSessionDelete(session)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "copy-last", Title: "copy the selected agent's last response"}, func(session conversation.Session, _ string) error {
			return a.copyLastAssistant(session.ID, d.notice)
		}},
		{extensions.CommandDescriptor{Name: "queue", Title: "inspect the selected agent's waiting replies"}, func(session conversation.Session, _ string) error {
			var rows []string
			for i, entry := range d.queue.Snapshot(session.ID).Waiting() {
				rows = append(rows, fmt.Sprintf("%d. %s", i+1, entry.Message.Text))
				rows = append(rows, attachmentLines(entry.Message)...)
			}
			if len(rows) == 0 {
				return errors.New("this agent has no queued replies")
			}
			a.reader.open(nil, paragraphDocument("Queued replies", d.title(session), rows))
			return nil
		}},
	}
	var commands []localCommand
	for _, action := range actions {
		commands = append(commands, localCommand{
			Descriptor: action.descriptor,
			Available: func(*app) extensions.CommandAvailability {
				if _, ok := selected(); !ok {
					return extensions.CommandUnavailable("select an agent to reply")
				}
				return extensions.CommandAvailable()
			},
			Run: func(_ *app, argument string) error {
				session, ok := selected()
				if !ok {
					return errors.New("select an agent to reply")
				}
				return action.run(session, argument)
			},
		})
	}
	return commandGroup(commandCategorySessions, commands...)
}

func (a *app) showAgentPalette(d *agentDashboard) {
	if d.target == (agentTarget{}) {
		d.dispatchIn(d.workspace)
	}
	current := a.agentDraftCurrent(d)
	palette := a.newCommandPalette("Agent commands", &d.commands, func(item base.Candidate) {
		if !current() {
			d.notice("agent selection changed · reopen commands")
			return
		}
		name := item.Text
		if availability := d.commands.availability(name, a); !availability.Enabled() {
			d.notice("/" + name + " unavailable: " + availability.Reason())
			return
		}
		if !d.commands.arguments(name).TakesInput() || name == "attach" {
			d.runCommand(name, "", func() {})
			return
		}
		message, err := d.editor.message()
		if err != nil {
			d.notice(err.Error())
			return
		}
		if message.Text != "" {
			d.notice("finish the current draft before entering /" + name + " arguments")
			return
		}
		if !d.focusEditor() {
			return
		}
		d.editor.Controller().Insert("/" + name + " ")
	})
	d.inputDialog = palette.dialog
	palette.show(nil)
}
