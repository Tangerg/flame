package terminal

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

const commandPrefix = "/"

// A command returns errCommandUsage when it cannot read its argument. Its
// descriptor then says what to write.
var errCommandUsage = errors.New("command argument does not match its usage")

func parseSlashCommand(line string) (name, argument string, ok bool) {
	line = strings.TrimLeftFunc(line, unicode.IsSpace)
	if !strings.HasPrefix(line, commandPrefix) {
		return "", "", false
	}
	name, argument, _ = strings.Cut(strings.TrimPrefix(line, commandPrefix), " ")
	return name, argument, true
}

func splitCommandArgument(value string) (identity, remainder string, ok bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", "", false
	}
	boundary := strings.IndexFunc(value, unicode.IsSpace)
	if boundary < 0 {
		return value, "", true
	}
	return value[:boundary], strings.TrimSpace(value[boundary:]), true
}

type localCommand struct {
	Shortcut    keymap.Action
	StagesDraft bool
	Descriptor  extensions.CommandDescriptor
	Available   func(*app) extensions.CommandAvailability
	Run         func(*app, string) error
}

func (l localCommand) validate() error {
	if err := l.Descriptor.Validate(); err != nil {
		return err
	}
	if l.Run == nil {
		return fmt.Errorf("slash command %q has no handler", l.Descriptor.Name)
	}
	return nil
}
