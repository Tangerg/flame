package terminal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/oolong/ui/base"
)

type registeredCommand struct {
	order     int
	shortcut  string
	category  string
	arguments extensions.Arguments
	run       func(string, func())
	evaluate  func(*app) extensions.CommandAvailability
}

func (r registeredCommand) availability(host *app) (availability extensions.CommandAvailability) {
	if r.evaluate == nil {
		return extensions.CommandAvailable()
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			availability = extensions.CommandUnavailable(fmt.Sprintf("availability check panicked: %v", recovered))
		}
	}()
	return r.evaluate(host)
}

type commandCatalog struct {
	index  base.Commands[registeredCommand]
	recent []string
}

func (c *commandCatalog) add(owner string, descriptor extensions.CommandDescriptor, shortcut string, run func(string, func()), evaluate func(*app) extensions.CommandAvailability) error {
	for _, identity := range descriptor.Identities() {
		if existing, _, found := c.index.Lookup(identity); found {
			return fmt.Errorf("plugin %s command /%s conflicts with /%s", owner, descriptor.Name, existing.Name)
		}
	}
	c.index.Add(base.Command{
		Name: descriptor.Name, Title: descriptor.Title, Aliases: descriptor.Aliases,
	}, registeredCommand{
		order: c.index.Len(), shortcut: shortcut, category: descriptor.CategoryLabel(), arguments: descriptor.Arguments, run: run, evaluate: evaluate,
	})
	return nil
}

func (c *commandCatalog) lookup(identity string) (base.Command, bool) {
	command, _, found := c.index.Lookup(identity)
	return command, found
}

const recentCommands = 3

func (c *commandCatalog) used(name string) {
	c.index.Used(name)
	c.recent = slices.DeleteFunc(c.recent, func(recent string) bool { return recent == name })
	c.recent = slices.Insert(c.recent, 0, name)
	c.recent = c.recent[:min(len(c.recent), recentCommands)]
}

// grouped lists the commands used last and then all of them by category, in the
// order in which they were registered. An entry without a command is a heading.
func (c *commandCatalog) grouped(host *app) []base.Candidate {
	var rows []base.Candidate
	group := func(title string, names []string) {
		if len(names) == 0 {
			return
		}
		if len(rows) > 0 {
			rows = append(rows, base.Candidate{})
		}
		rows = append(rows, base.Candidate{Label: title})
		for _, name := range names {
			command, registered, _ := c.index.Lookup(name)
			rows = append(rows, base.Candidate{
				Text: name, Label: commandPrefix + name, Detail: commandDetail(command, registered.availability(host)),
			})
		}
	}
	group("Recent", slices.DeleteFunc(slices.Clone(c.recent), func(name string) bool {
		_, found := c.lookup(name)
		return !found
	}))
	commands := c.index.Find("")
	slices.SortFunc(commands, func(left, right base.CommandMatch[registeredCommand]) int {
		return cmp.Compare(left.Value.order, right.Value.order)
	})
	var categories []string
	names := make(map[string][]string)
	for _, command := range commands {
		category := command.Value.category
		if names[category] == nil {
			categories = append(categories, category)
		}
		names[category] = append(names[category], command.Command.Name)
	}
	for _, category := range categories {
		group(category, names[category])
	}
	return rows
}

func (c *commandCatalog) category(name string) string {
	_, command, found := c.index.Lookup(name)
	if !found {
		return ""
	}
	return command.category
}

func (c *commandCatalog) shortcut(name string) string {
	_, command, found := c.index.Lookup(name)
	if !found {
		return ""
	}
	return command.shortcut
}

func (c *commandCatalog) arguments(name string) extensions.Arguments {
	_, command, _ := c.index.Lookup(name)
	return command.arguments
}

type commandMatches struct {
	// named holds the commands with a name, or a part of one, that starts with
	// the query. worded adds those with such a word in their description.
	// spelled holds the names with its letters in order. Letters scattered over
	// a description are no match: Enter runs what the list highlights.
	named, worded, spelled []base.Candidate
}

func (c *commandCatalog) search(query string, host *app, detail func(base.Command, extensions.CommandAvailability) string) commandMatches {
	prefix := strings.ToLower(query)
	starts := func(value, boundary string) bool {
		return strings.Contains(boundary+strings.ToLower(value), boundary+prefix)
	}
	var found commandMatches
	for _, item := range c.index.Candidates(query, func(command base.Command) string {
		return detail(command, c.availability(command.Name, host))
	}) {
		command, _, _ := c.index.Lookup(item.Text)
		named := starts(command.Name, "-") ||
			slices.ContainsFunc(command.Aliases, func(alias string) bool { return starts(alias, "-") })
		if named {
			found.named = append(found.named, item)
		}
		if named || starts(item.Detail, " ") {
			found.worded = append(found.worded, item)
		}
		if len(item.DetailMatches) == 0 {
			found.spelled = append(found.spelled, item)
		}
	}
	return found
}

func commandDetail(command base.Command, availability extensions.CommandAvailability) string {
	if !availability.Enabled() {
		return "unavailable: " + availability.Reason()
	}
	return command.Title
}

func (c *commandCatalog) detail(name string, host *app) string {
	command, registered, _ := c.index.Lookup(name)
	return commandDetail(command, registered.availability(host))
}

func (c *commandCatalog) availability(name string, host *app) extensions.CommandAvailability {
	_, command, found := c.index.Lookup(name)
	if !found {
		return extensions.CommandAvailable()
	}
	return command.availability(host)
}

func (c *commandCatalog) addLocal(command localCommand, shortcut string, host *app, notify func(string)) error {
	if err := command.validate(); err != nil {
		return err
	}
	return c.add(extensions.HostNamespace, command.Descriptor, shortcut, func(argument string, accept func()) {
		if !command.StagesDraft {
			accept()
			argument = strings.TrimLeftFunc(argument, unicode.IsSpace)
		}
		err := runLocalCommandSafely(command, host, argument)
		if errors.Is(err, errCommandUsage) {
			err = command.Descriptor.Arguments.UsageError(command.Descriptor.Name)
		}
		if err != nil {
			notify(err.Error())
		}
	}, command.Available)
}

func (a *app) registerCommands() {
	a.commands.index.Clear()
	for _, command := range builtinCommands() {
		var shortcut string
		if command.Shortcut != "" {
			shortcut = firstKey(a.keys.application, command.Shortcut)
		}
		if err := a.commands.addLocal(command, shortcut, a, a.message); err != nil {
			a.message(err.Error())
		}
	}
	a.extensions.registerCommands(&a.commands)
	a.screens.plugins.registerViewCommands(a)
	if token, ok := a.composer.popup.CurrentToken(); ok && token.Trigger.Prefix == commandPrefix {
		a.composer.popup.Refresh()
	}
}

const allArgument = "all"

func isAllArgument(argument string) bool { return strings.EqualFold(argument, allArgument) }

func (e *localExtensions) executeCommand(pluginID string, command extensions.SlashCommand, argument string, accept func()) {
	name := command.Descriptor.Name
	e.status.notify("running /" + name)
	request := extensions.CommandRequest{
		Argument: strings.TrimLeftFunc(argument, unicode.IsSpace), Workspace: e.session.current.Workspace.Path, SessionID: e.session.current.ID,
		LocalDirectory: authoringDirectory(e.localDirectory, e.session.current.Workspace.Path),
	}
	started := e.tasks.session(pluginCommandSlot(pluginID),
		func(ctx context.Context) (extensions.CommandResult, error) {
			return executeCommandSafely(ctx, command, request)
		},
		func(result extensions.CommandResult, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				e.notify(err.Error())
				return
			}
			message := strings.TrimSpace(result.Message)
			if message == "" {
				message = "completed /" + name
			}
			e.notify(message)
		},
	)
	if !started {
		e.notify("could not start /" + name)
		return
	}
	accept()
}

func executeCommandSafely(ctx context.Context, command extensions.SlashCommand, request extensions.CommandRequest) (result extensions.CommandResult, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("command /%s panicked: %v", command.Descriptor.Name, recovered)
		}
	}()
	return command.Execute(ctx, request)
}

func runLocalCommandSafely(command localCommand, host *app, argument string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("command /%s panicked: %v", command.Descriptor.Name, recovered)
		}
	}()
	return command.Run(host, argument)
}

func (c *commandCatalog) invocation(name, argument string, host *app) (registeredCommand, error) {
	command, registration, ok := c.index.Lookup(name)
	if !ok {
		return registeredCommand{}, fmt.Errorf("unknown command: /%s", name)
	}
	if availability := registration.availability(host); !availability.Enabled() {
		return registeredCommand{}, fmt.Errorf("/%s unavailable: %s", command.Name, availability.Reason())
	}
	if err := registration.arguments.ValidateInvocation(command.Name, argument); err != nil {
		return registeredCommand{}, err
	}
	c.used(command.Name)
	return registration, nil
}

func (a *app) runCommand(name, argument string, accept func()) {
	registration, err := a.commands.invocation(name, argument, a)
	if err != nil {
		a.message(err.Error())
		return
	}
	registration.run(argument, accept)
}

func (a *app) pendingDraft() (bool, error) {
	message, err := a.composer.message()
	if err != nil {
		return false, err
	}
	if _, _, command := parseSlashCommand(message.Text); command {
		return len(message.Attachments) != 0, nil
	}
	return !message.IsEmpty(), nil
}
