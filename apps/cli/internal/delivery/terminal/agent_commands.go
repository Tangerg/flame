package terminal

import (
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
)

func (a *app) registerAgentCommands(d *agentDashboard) error {
	actions := map[string]func(string) error{
		"attach": func(path string) error {
			insertion, err := d.editor.resolveAttachment(path)
			if err != nil {
				return err
			}
			d.editor.attach(insertion.item)
			d.notice(insertion.notice())
			return nil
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
	for _, command := range builtinCommands() {
		run := actions[command.Descriptor.Name]
		if run == nil {
			continue
		}
		err := d.commands.add(extensions.HostNamespace, command.Descriptor, func(argument string, accept func()) {
			accept()
			if err := run(strings.TrimSpace(argument)); err != nil {
				d.notice(err.Error())
			}
		}, nil)
		if err != nil {
			return err
		}
	}
	d.runCommand = func(name, argument string, message authoring.Message) {
		command, err := d.commands.invocation(name, argument, a)
		if err != nil {
			d.notice(err.Error())
			return
		}
		command.run(argument, func() {
			d.replaceDraft(authoring.Message{Attachments: message.Attachments})
		})
	}
	return nil
}
