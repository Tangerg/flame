package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/oolong/ui/base"
)

type registeredCommand struct {
	category  string
	arguments extensions.ArgumentMode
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
	index base.Commands[registeredCommand]
}

func newCommandCatalog() commandCatalog { return commandCatalog{} }

func (c *commandCatalog) reset() {
	for _, found := range c.index.Find("") {
		c.index.Remove(found.Command.Name)
	}
}

func (c *commandCatalog) add(owner string, descriptor extensions.CommandDescriptor, run func(string, func()), evaluate func(*app) extensions.CommandAvailability) error {
	for _, identity := range descriptor.Identities() {
		if existing, _, found := c.index.Lookup(identity); found {
			return fmt.Errorf("plugin %s command /%s conflicts with /%s", owner, descriptor.Name, existing.Name)
		}
	}
	c.index.Add(base.Command{
		Name: descriptor.Name, Title: descriptor.Title, Aliases: descriptor.Aliases,
	}, registeredCommand{
		category: descriptor.CategoryLabel(), arguments: descriptor.Arguments, run: run, evaluate: evaluate,
	})
	return nil
}

func (c *commandCatalog) find(query string) []base.Found {
	found := c.index.Find(query)
	exact, _, ok := c.index.Lookup(query)
	if !ok {
		return found
	}
	for index := range found {
		if found[index].Command.Name != exact.Name {
			continue
		}
		if index > 0 {
			exactMatch := found[index]
			copy(found[1:index+1], found[:index])
			found[0] = exactMatch
		}
		return found
	}
	return append([]base.Found{{Command: exact}}, found...)
}

func (c *commandCatalog) lookup(identity string) (base.Command, bool) {
	command, _, found := c.index.Lookup(identity)
	return command, found
}

func (c *commandCatalog) used(name string) {
	c.index.Used(name)
}

func (c *commandCatalog) category(name string) string {
	_, command, found := c.index.Lookup(name)
	if !found {
		return ""
	}
	return command.category
}

func (c *commandCatalog) arguments(name string) extensions.ArgumentMode {
	_, command, found := c.index.Lookup(name)
	if !found {
		return extensions.NoArguments
	}
	return command.arguments
}

func (c *commandCatalog) availability(name string, host *app) extensions.CommandAvailability {
	_, command, found := c.index.Lookup(name)
	if !found {
		return extensions.CommandAvailable()
	}
	return command.availability(host)
}

func (c *commandCatalog) addLocal(command localCommand, host *app, notify func(string)) error {
	if err := command.validate(); err != nil {
		return err
	}
	return c.add(extensions.HostNamespace, command.Descriptor, func(argument string, accept func()) {
		if !command.StagesDraft {
			accept()
			argument = strings.TrimLeftFunc(argument, unicode.IsSpace)
		}
		if err := runLocalCommandSafely(command, host, argument); err != nil {
			notify(err.Error())
		}
	}, command.Available)
}

func (a *app) registerCommands() {
	a.commands.reset()
	for _, command := range builtinCommands() {
		if err := a.commands.addLocal(command, a, a.message); err != nil {
			a.message(err.Error())
		}
	}
	a.extensions.registerCommands(&a.commands)
	a.screens.plugins.registerViewCommands(a)
}

const allArgument = "all"

func isAllArgument(argument string) bool { return strings.EqualFold(argument, allArgument) }

func (e *localExtensions) executeCommand(pluginID string, command extensions.SlashCommand, argument string, accept func()) {
	name := command.Descriptor.Name
	e.status.note("running /" + name)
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
	a.operations.Cancel(completionOperation)
	a.completion.popup.Dismiss()
	registration.run(argument, accept)
}

func (a *app) pendingDraft() (bool, error) {
	message, err := a.composer.message()
	if err != nil {
		return false, err
	}
	if _, _, command := parseSlashCommand(message.Text); command {
		message.Text = ""
	}
	return !message.IsEmpty(), nil
}
