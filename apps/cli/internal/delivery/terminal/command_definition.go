package terminal

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

const commandPrefix = "/"

// A command returns errCommandUsage when it cannot read its argument. Its
// descriptor then says what to write.
var errCommandUsage = errors.New("command argument does not match its usage")

func parseSlashCommand(line string) (name, argument string, ok bool) {
	line, ok = strings.CutPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), commandPrefix)
	if !ok {
		return "", "", false
	}
	// Match the editor's token boundary. /steer keeps everything after
	// the first separator, including any indentation.
	for offset, r := range line {
		if unicode.IsSpace(r) {
			return line[:offset], line[offset+utf8.RuneLen(r):], true
		}
	}
	return line, "", true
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
	Shortcut   keymap.Action
	Descriptor extensions.CommandDescriptor
	Available  func(*app) extensions.CommandAvailability
	Run        func(*app, string) error
	// Stage sees the original draft and decides when to consume the command.
	Stage func(*app, string, func()) error
}

func (l localCommand) validate() error {
	if err := l.Descriptor.Validate(); err != nil {
		return err
	}
	if (l.Run == nil) == (l.Stage == nil) {
		return fmt.Errorf("slash command %q needs exactly one handler", l.Descriptor.Name)
	}
	return nil
}
