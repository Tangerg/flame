package terminal

import (
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/layout"
)

type commandPaletteItem struct {
	command      base.Command
	category     string
	matched      []int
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
		return
	}
	a.runCommand(command.Name, "", func() {})
}

func (a *app) showCommandPalette() {
	a.palette.show(a.commands.paletteItems(a, ""))
}

func (a *app) newCommandPalette(title string, catalog *commandCatalog, choose func(commandPaletteItem)) *pickerDialog[commandPaletteItem] {
	var palette *pickerDialog[commandPaletteItem]
	palette = newPickerDialog(pickerDialogConfig[commandPaletteItem]{
		queryChanged: func(query string) { palette.picker.SetItems(catalog.paletteItems(a, query)) },
		stack:        &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs, title: title, search: "search commands",
		where: layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label: func(item commandPaletteItem) string { return commandPrefix + item.command.Name },
		detail: func(item commandPaletteItem) string {
			if !item.availability.Enabled() {
				return item.category + " · unavailable: " + item.availability.Reason()
			}
			return item.category + format.Separator + item.command.Title
		},
		choose: choose,
	})
	palette.picker.total = catalog.index.Len
	palette.picker.matched = func(item commandPaletteItem) []int { return item.matched }
	return palette
}

func (c *commandCatalog) paletteItems(a *app, query string) []commandPaletteItem {
	query = strings.TrimPrefix(strings.TrimSpace(query), commandPrefix)
	found := c.index.Find(query)
	if query != "" {
		// Descriptions and categories are discoverable in the palette after
		// matching the same command spellings as inline completion.
		seen := make(map[string]bool, len(found))
		for _, match := range found {
			seen[match.Command.Name] = true
		}
		for _, entry := range c.index.Find("") {
			cmd := entry.Command
			if seen[cmd.Name] {
				continue
			}
			if _, ok := fuzzy.Score(query, c.category(cmd.Name)+" "+cmd.Title); ok {
				found = append(found, entry)
			}
		}
	}
	commands := make([]commandPaletteItem, 0, len(found))
	for _, match := range found {
		commands = append(commands, commandPaletteItem{
			command: match.Command, category: c.category(match.Command.Name), matched: prefixedMatches(commandPrefix, match.At),
			availability: c.availability(match.Command.Name, a),
		})
	}
	return commands
}
