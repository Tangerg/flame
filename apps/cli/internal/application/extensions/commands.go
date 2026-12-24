package extensions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type SlashCommand struct {
	Descriptor CommandDescriptor
	Execute    func(context.Context, CommandRequest) (CommandResult, error)
}

type OwnedCommand struct {
	PluginID string
	Command  SlashCommand
}

// Arguments is what a command accepts after its name. The zero value accepts
// nothing. The usage is shown to people, such as "<title>" or "[path]".
type Arguments struct {
	usage    string
	required bool
}

func Required(usage string) Arguments { return Arguments{usage: usage, required: true} }
func Optional(usage string) Arguments { return Arguments{usage: usage} }

func (a Arguments) TakesInput() bool { return a.usage != "" }
func (a Arguments) Required() bool   { return a.required }
func (a Arguments) Usage() string    { return a.usage }

func (a Arguments) UsageError(name string) error {
	return fmt.Errorf("usage: /%s %s", name, a.usage)
}

func (a Arguments) ValidateInvocation(name, argument string) error {
	present := strings.TrimSpace(argument) != ""
	switch {
	case present && !a.TakesInput():
		return fmt.Errorf("/%s does not accept arguments", name)
	case !present && a.required:
		return a.UsageError(name)
	}
	return nil
}

type CommandDescriptor struct {
	Name      string
	Title     string
	Category  string
	Aliases   []string
	Arguments Arguments
}

func (c CommandDescriptor) Validate() error {
	switch {
	case c.Name == "":
		return errors.New("slash command has no name")
	case !validCommandIdentity(c.Name):
		return fmt.Errorf("slash command %q has an invalid name", c.Name)
	case strings.TrimSpace(c.Title) == "":
		return fmt.Errorf("slash command %q has no title", c.Name)
	case c.Arguments.required && c.Arguments.usage == "":
		return fmt.Errorf("slash command %q requires arguments it does not describe", c.Name)
	default:
		return c.validateAliases()
	}
}

func (c CommandDescriptor) validateAliases() error {
	seen := map[string]struct{}{c.Name: {}}
	for _, alias := range c.Aliases {
		if !validCommandIdentity(alias) {
			return fmt.Errorf("slash command %q has invalid alias %q", c.Name, alias)
		}
		if _, duplicate := seen[alias]; duplicate {
			return fmt.Errorf("slash command %q repeats name or alias %q", c.Name, alias)
		}
		seen[alias] = struct{}{}
	}
	return nil
}

const InstalledViewCommandPrefix = "view:"

func validCommandIdentity(value string) bool {
	return value != "" && !strings.HasPrefix(value, InstalledViewCommandPrefix) && utf8.ValidString(value) && !strings.ContainsRune(value, '/') &&
		!strings.ContainsFunc(value, func(character rune) bool { return unicode.IsSpace(character) || !unicode.IsPrint(character) })
}

func (c CommandDescriptor) CategoryLabel() string {
	if category := strings.TrimSpace(c.Category); category != "" {
		return category
	}
	return "General"
}

func (c CommandDescriptor) Identities() []string {
	return append([]string{c.Name}, c.Aliases...)
}

type CommandAvailability struct {
	reason string
}

func CommandAvailable() CommandAvailability { return CommandAvailability{} }

func CommandUnavailable(reason string) CommandAvailability {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "not available in the current context"
	}
	return CommandAvailability{reason: reason}
}

func (a CommandAvailability) Enabled() bool { return a.reason == "" }

func (a CommandAvailability) Reason() string { return a.reason }

type CommandRequest struct {
	Argument       string
	Workspace      string
	LocalDirectory string
	SessionID      string
}

type CommandResult struct {
	Message string
}

func (s SlashCommand) validate() error {
	if err := s.Descriptor.Validate(); err != nil {
		return err
	}
	if s.Execute == nil {
		return fmt.Errorf("slash command %q has no handler", s.Descriptor.Name)
	}
	return nil
}
