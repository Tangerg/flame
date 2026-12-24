package terminal

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
)

func (a *app) chooseCommand(item base.Candidate) {
	name := item.Text
	if availability := a.commands.availability(name, a); !availability.Enabled() {
		a.message("/" + name + " unavailable: " + availability.Reason())
		return
	}
	if a.commands.arguments(name).Required() {
		if !a.composer.Controller().Empty() {
			a.message("stash the current draft before entering /" + name + " arguments")
			return
		}
		a.composer.Controller().SetText("/" + name + " ")
		a.focusPrompt()
		return
	}
	a.runCommand(name, "", func() {})
}

func (a *app) showCommandPalette() {
	a.palette.show(nil)
}

func (a *app) newCommandPalette(title string, catalog *commandCatalog, choose func(base.Candidate)) *pickerDialog[base.Candidate] {
	palette := newPickerDialog(pickerDialogConfig[base.Candidate]{
		source: func(_ context.Context, query string, deliver func(base.Matches[base.Candidate])) {
			query = strings.TrimPrefix(strings.TrimSpace(query), commandPrefix)
			found := catalog.search(query, a, func(command base.Command, availability extensions.CommandAvailability) string {
				return commandDetail(command, availability) + format.Separator + catalog.category(command.Name)
			})
			items := found.worded
			if len(items) == 0 {
				items = found.spelled
			}
			for i := range items {
				items[i] = items[i].WithPrefix(commandPrefix)
			}
			deliver(base.Matches[base.Candidate]{Items: items})
		},
		stack: a.stack, theme: a.prompt.theme, title: title, search: "search commands",
		where:  layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label:  base.Candidate.DisplayLabel,
		detail: func(item base.Candidate) string { return item.Detail },
		choose: choose,
	})
	palette.picker.total = catalog.index.Len
	palette.picker.paint = newCompletionRows(a.prompt.theme.Glyphs, catalog).paint
	palette.picker.matched = func(item base.Candidate) ([]int, []int) { return item.LabelMatches, item.DetailMatches }
	return palette
}
