package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
)

type commandPaletteItem struct {
	command      base.Command
	category     string
	availability extensions.CommandAvailability
}

func (a *app) chooseCommand(item commandPaletteItem) {
	command := item.command
	if !item.availability.Enabled() {
		a.message("/" + command.Name + " unavailable: " + item.availability.Reason())
		return
	}
	if a.commands.arguments(command.Name).TakesInput() {
		if !a.composer.Controller().Empty() {
			a.message("stash the current draft before entering /" + command.Name + " arguments")
			return
		}
		a.composer.Controller().SetText("/" + command.Name + " ")
		a.shell.FocusPrompt()
		a.composer.scheduleDraftPersistence()
		return
	}
	a.runCommand(command.Name, "", func() {})
}

func (a *app) showCommandPalette() {
	a.palette.show(a.commands.paletteItems(a))
}

func (a *app) newCommandPalette(title string, choose func(commandPaletteItem)) *pickerDialog[commandPaletteItem] {
	return newPickerDialog(pickerDialogConfig[commandPaletteItem]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs, title: title, search: "search commands",
		where: layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label: func(item commandPaletteItem) string { return "/" + item.command.Name },
		detail: func(item commandPaletteItem) string {
			if !item.availability.Enabled() {
				return item.category + " · unavailable: " + item.availability.Reason()
			}
			return item.category + format.Separator + item.command.Title
		},
		choose: choose,
	})
}

func (c *commandCatalog) paletteItems(a *app) []commandPaletteItem {
	found := c.find("")
	commands := make([]commandPaletteItem, 0, len(found))
	for _, match := range found {
		commands = append(commands, commandPaletteItem{
			command: match.Command, category: c.category(match.Command.Name),
			availability: c.availability(match.Command.Name, a),
		})
	}
	return commands
}
