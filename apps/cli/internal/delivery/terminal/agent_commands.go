package terminal

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
)

const commandCategoryAgents = "Agents"

var errNoAgentSelected = errors.New("select an agent first")

// agentCommand is what the dashboard changes in a command of the conversation
// screen. An empty field keeps what the command has.
type agentCommand struct {
	category string
	title    string
	aliases  []string
	run      func(argument string) error
	stage    func(argument string, accept func()) error
}

func (c agentCommand) adapt(command localCommand) localCommand {
	descriptor := &command.Descriptor
	descriptor.Category = cmp.Or(c.category, descriptor.Category)
	descriptor.Title = cmp.Or(c.title, descriptor.Title)
	if c.aliases != nil {
		descriptor.Aliases = c.aliases
	}
	if c.run != nil {
		command.Run = func(_ *app, argument string) error { return c.run(strings.TrimSpace(argument)) }
		command.Available = nil
	}
	if c.stage != nil {
		command.Stage = func(_ *app, argument string, accept func()) error { return c.stage(argument, accept) }
	}
	return command
}

func (a *app) sharedAgentCommands(d *agentDashboard) map[string]agentCommand {
	b := a.sessions
	return map[string]agentCommand{
		"models":       {},
		"roles":        {},
		paletteCommand: {run: func(string) error { a.showAgentPalette(d); return nil }},
		"history":      {run: func(string) error { return a.showAgentHistory(d) }},
		"voice":        {run: func(string) error { return a.dictateAgentPrompt(d) }},
		"shortcuts":    {title: "Show the keys of the dashboard", run: func(string) error { a.showAgentShortcuts(d); return nil }},
		"new":          {category: commandCategoryAgents, title: "Write a task for a new agent", run: func(string) error { d.dispatchIn(d.workspace); return nil }},
		"sessions":     {category: commandCategoryAgents, title: "Search the agents", run: func(string) error { b.pane.focusOverview(); b.pane.searchAgents(true); return nil }},
		"workspace": {
			category: commandCategoryAgents, title: "Choose where new agents work", aliases: []string{"cd"},
			run: func(argument string) error { return a.chooseAgentWorkspace(d, argument) },
		},
		"usage": {category: commandCategoryAgents, run: func(argument string) error { return a.screens.usage.ShowUsage(d.target.sessionID, argument) }},
		"vim-mode": {run: func(string) error {
			a.toggleVimMode()
			d.vim = a.settings.UI.VimMode
			if d.vim {
				d.notices.tell("Vim mode on · j/k move · i reply")
			} else {
				d.notices.tell("Vim mode off")
			}
			return nil
		}},
		"attach": {stage: func(argument string, accept func()) error {
			if path := strings.TrimSpace(argument); path != "" {
				return d.editor.attachPath(path, accept, d.notices.tell)
			}
			accept()
			return a.chooseAgentAttachment(d)
		}},
		"detach": {run: func(argument string) error {
			name, err := d.editor.detach(argument)
			if err != nil {
				return err
			}
			if name == "" {
				d.notices.tell("removed all attachments")
			} else {
				d.notices.tell("detached " + attachmentLabel(name))
			}
			return nil
		}},
		"attachments": {title: "See the attached files", run: func(string) error {
			message, err := d.editor.message()
			if err != nil {
				return err
			}
			if len(message.Attachments) == 0 {
				return errors.New("the composer has no attachments")
			}
			a.reader.open(nil, paragraphDocument("Attachments", "Local files for this prompt", attachmentLines(message)))
			return nil
		}},
	}
}

func (a *app) registerAgentCommands(d *agentDashboard) error {
	b := a.sessions
	commands := a.selectedAgentCommands(d)
	shared := a.sharedAgentCommands(d)
	for _, command := range builtinCommands(func(*app) string { return d.targetWorkspace() }) {
		change, offered := shared[command.Descriptor.Name]
		if offered || command.Descriptor.Category == commandCategoryFiles {
			commands = append(commands, change.adapt(command))
		}
	}
	commands = append(commands, commandGroup(commandCategoryAgents,
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "worktree", Title: "Choose or create a Git worktree"}, Available: requiresRuntimeFeature(protocol.FeatureGit), Run: func(*app, string) error { d.chooseWorktree(); return nil }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "group", Title: "Group the agents by workspace or state"}, Run: func(*app, string) error { b.pane.toggleGrouping(); return nil }},
		localCommand{Descriptor: extensions.CommandDescriptor{Name: "pending", Title: "Review new agents that are not confirmed yet"}, Run: func(*app, string) error { d.reviewOpenings(); return nil }},
	)...)
	for _, command := range commands {
		if err := d.commands.addLocal(command, "", a, d.notices); err != nil {
			return err
		}
	}
	d.runCommand = func(name, argument string, accept func()) {
		d.notices.tell("")
		command, err := d.commands.invocation(name, argument, a)
		if err != nil {
			d.notices.warn(err.Error())
			return
		}
		command.run(argument, accept)
	}
	return nil
}

func (a *app) selectedAgentCommands(d *agentDashboard) []localCommand {
	b := a.sessions
	selected := func() (conversation.Card, bool) {
		if !b.dashboardOpen() || b.pane.dashboard != d || d.target.sessionID == "" {
			return conversation.Card{}, false
		}
		session, ok := chosenSession(b.pane.picker.List().PresentedCurrent())
		return session, ok && session.ID == d.target.sessionID
	}
	actions := []struct {
		descriptor extensions.CommandDescriptor
		run        func(conversation.Card, string) error
	}{
		{extensions.CommandDescriptor{Name: "open", Title: "Open the selected agent"}, func(session conversation.Card, _ string) error {
			b.pane.picker.List().Do(base.Activate)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "pin", Aliases: []string{"favorite"}, Title: "Pin or unpin the selected agent"}, func(session conversation.Card, _ string) error {
			b.toggleSessionFavorite(session)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "rename", Title: "Rename the selected agent", Arguments: extensions.Optional("[title]")}, func(session conversation.Card, title string) error {
			b.rename(session, title)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "stop", Title: "Stop the selected agent"}, func(session conversation.Card, _ string) error {
			request, ok := b.pane.stopTarget(session)
			if !ok {
				return errors.New("the selected agent has no run to stop")
			}
			d.stopRun(session, request)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "delete", Title: "Delete the selected agent"}, func(session conversation.Card, _ string) error {
			if session.Activity != protocol.SessionStatusIdle {
				return errors.New("wait for the selected agent to become idle")
			}
			b.openSessionDelete(session)
			return nil
		}},
		{extensions.CommandDescriptor{Name: "copy-last", Title: "Copy the last reply of the selected agent"}, func(session conversation.Card, _ string) error {
			return a.copyLastAssistant(session.Key(), d.notices)
		}},
		{extensions.CommandDescriptor{Name: "queue", Title: "See the replies waiting for the selected agent"}, func(session conversation.Card, _ string) error {
			var rows []string
			for i, prompt := range a.queue.View(session.ID).Waiting {
				rows = append(rows, fmt.Sprintf("%d. %s", i+1, prompt.Message.Text))
				rows = append(rows, attachmentLines(prompt.Message)...)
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
					return extensions.CommandUnavailable(errNoAgentSelected.Error())
				}
				return extensions.CommandAvailable()
			},
			Run: func(_ *app, argument string) error {
				session, ok := selected()
				if !ok {
					return errNoAgentSelected
				}
				return action.run(session, argument)
			},
		})
	}
	return commandGroup(commandCategoryAgents, commands...)
}

func (a *app) showAgentPalette(d *agentDashboard) {
	if d.target == (agentTarget{}) {
		d.dispatchIn(d.workspace)
	}
	current := a.agentDraftCurrent(d)
	palette := a.newCommandPalette("Agent commands", &d.commands, func(item base.Candidate) {
		if !current() {
			d.notices.warn("another agent is selected now, open the commands again")
			return
		}
		name := item.Text
		if err := d.commands.refusal(name, a); err != nil {
			d.notices.warn(err.Error())
			return
		}
		if !d.commands.arguments(name).Required() {
			d.runCommand(name, "", func() {})
			return
		}
		message, err := d.editor.message()
		if err != nil {
			d.notices.warn(err.Error())
			return
		}
		if message.Text != "" {
			d.notices.warn("finish the current draft before you use /" + name)
			return
		}
		if !d.focusEditor() {
			return
		}
		d.editor.Controller().Insert("/" + name + " ")
	})
	d.inputDialog = palette.dialog
	palette.search()
}
