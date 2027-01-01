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
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/base"
)

type registeredCommand struct {
	order     int
	shortcut  string
	category  string
	arguments extensions.Arguments
	// run is nil for a name that means something to the agent, which reads it in
	// the message.
	run      func(string, func())
	evaluate func(*app) extensions.CommandAvailability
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

// forAgent reports that a message starting with the name goes to the agent.
func (c *commandCatalog) forAgent(name string) bool {
	_, command, found := c.index.Lookup(name)
	return found && command.run == nil
}

// parse reads a draft that runs a command instead of going to the agent.
func (c *commandCatalog) parse(draft string) (name, argument string, ok bool) {
	name, argument, ok = parseSlashCommand(draft)
	return name, argument, ok && !c.forAgent(name)
}

const (
	recentCommands = 3
	paletteCommand = "help"
)

func (c *commandCatalog) used(name string) {
	if name == paletteCommand {
		return
	}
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

func (c *commandCatalog) acceptsArguments(name, argument string) bool {
	_, command, found := c.index.Lookup(name)
	return found && command.arguments.ValidateInvocation(name, argument) == nil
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
	// What cannot run comes last unless it is spelled out.
	exact, _ := c.lookup(query)
	var ready, held []base.Candidate
	for _, item := range c.index.Candidates(query, func(command base.Command) string {
		return detail(command, c.availability(command.Name, host))
	}) {
		if item.Text == exact.Name || c.availability(item.Text, host).Enabled() {
			ready = append(ready, item)
		} else {
			held = append(held, item)
		}
	}
	var found commandMatches
	for _, item := range slices.Concat(ready, held) {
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

// refusal says why a command cannot run now.
func (c *commandCatalog) refusal(name string, host *app) error {
	if availability := c.availability(name, host); !availability.Enabled() {
		return fmt.Errorf("/%s is not available: %s", name, availability.Reason())
	}
	return nil
}

func (c *commandCatalog) addLocal(command localCommand, shortcut string, host *app, to control.Notices) error {
	if err := command.validate(); err != nil {
		return err
	}
	return c.add(extensions.HostNamespace, command.Descriptor, shortcut, func(argument string, accept func()) {
		err := runLocalCommandSafely(command, host, argument, accept)
		if errors.Is(err, errCommandUsage) {
			err = command.Descriptor.Arguments.UsageError(command.Descriptor.Name)
		}
		if err != nil {
			to.Warn(err.Error())
		}
	}, command.Available)
}

func (a *app) registerCommands() {
	a.completion.replaceCommands(func() {
		a.commands.index.Clear()
		for _, command := range builtinCommands(currentWorkspacePath) {
			var shortcut string
			if command.Shortcut != "" {
				shortcut = control.FirstKey(a.keys.application, command.Shortcut)
			}
			if err := a.commands.addLocal(command, shortcut, a, a.status); err != nil {
				a.status.Warn(err.Error())
			}
		}
		a.extensions.registerCommands(&a.commands)
		a.screens.plugins.registerViewCommands(a)
		a.screens.skills.registerCommands(&a.commands)
	})
}

const allArgument = "all"

func isAllArgument(argument string) bool { return strings.EqualFold(argument, allArgument) }

func (e *localExtensions) executeCommand(pluginID string, command extensions.SlashCommand, argument string, accept func()) {
	name := command.Descriptor.Name
	request := extensions.CommandRequest{
		Argument: strings.TrimLeftFunc(argument, unicode.IsSpace), Workspace: e.session.Workspace.Path, SessionID: e.session.Info.ID,
		LocalDirectory: authoringDirectory(e.localDirectory, e.session.Workspace.Path),
	}
	started := e.tasks.announcing(e.status, "running /"+name).session(pluginCommandSlot(pluginID),
		func(ctx context.Context) (extensions.CommandResult, error) {
			return executeCommandSafely(ctx, command, request)
		},
		func(result extensions.CommandResult, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				warnFailed(e.status, "run /"+name, err)
				return
			}
			e.status.Tell(cmp.Or(strings.TrimSpace(result.Message), "completed /"+name))
		},
	)
	if !started {
		e.status.Warn("could not start /" + name)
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

func runLocalCommandSafely(command localCommand, host *app, argument string, accept func()) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("command /%s panicked: %v", command.Descriptor.Name, recovered)
		}
	}()
	if command.Stage != nil {
		return command.Stage(host, argument, accept)
	}
	accept()
	return command.Run(host, strings.TrimLeftFunc(argument, unicode.IsSpace))
}

func (c *commandCatalog) invocation(name, argument string, host *app) (registeredCommand, error) {
	command, registration, ok := c.index.Lookup(name)
	if !ok {
		return registeredCommand{}, fmt.Errorf("unknown command: /%s", name)
	}
	if err := c.refusal(name, host); err != nil {
		return registeredCommand{}, err
	}
	if err := registration.arguments.ValidateInvocation(name, argument); err != nil {
		return registeredCommand{}, err
	}
	c.used(command.Name)
	return registration, nil
}

func (a *app) runCommand(name, argument string, accept func()) {
	a.status.Tell("")
	registration, err := a.commands.invocation(name, argument, a)
	if err != nil {
		a.status.Warn(err.Error())
		return
	}
	registration.run(argument, accept)
}

func (a *app) pendingDraft() (bool, error) {
	message, err := a.composer.message()
	if err != nil {
		return false, err
	}
	if _, _, command := a.commands.parse(message.Text); command {
		return len(message.Attachments) != 0, nil
	}
	return !message.IsEmpty(), nil
}
