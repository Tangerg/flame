package terminal

import (
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
)

func (c *commandCatalog) paletteNeedsInput(name string) bool {
	switch name {
	case "attach", "approval", "rule-delete":
		return false
	default:
		return c.arguments(name).TakesInput()
	}
}

func (a *app) chooseCommand(item base.Candidate) {
	name := item.Text
	if availability := a.commands.availability(name, a); !availability.Enabled() {
		a.message("/" + name + " unavailable: " + availability.Reason())
		return
	}
	if a.commands.paletteNeedsInput(name) {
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
		source: func(query string, deliver func(string, []base.Candidate, error)) func() {
			query = strings.TrimPrefix(strings.TrimSpace(query), commandPrefix)
			items := catalog.index.Candidates(query, func(cmd base.Command) string {
				category := catalog.category(cmd.Name)
				if availability := catalog.availability(cmd.Name, a); !availability.Enabled() {
					return category + " · unavailable: " + availability.Reason()
				}
				return category + format.Separator + cmd.Title
			})
			for i := range items {
				items[i] = items[i].WithPrefix(commandPrefix)
			}
			deliver("", items, nil)
			return nil
		},
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs, title: title, search: "search commands",
		where:  layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label:  base.Candidate.DisplayLabel,
		detail: func(item base.Candidate) string { return item.Detail },
		choose: choose,
	})
	palette.picker.total = catalog.index.Len
	palette.picker.renderer = completionRows{base.DefaultCompletionRenderer{Marker: a.transcript.glyphs.Marker}}
	palette.picker.matched = func(item base.Candidate) ([]int, []int) { return item.LabelMatches, item.DetailMatches }
	return palette
}
