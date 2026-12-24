package terminal

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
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
	a.palette.search()
}

func (a *app) newCommandPalette(title string, catalog *commandCatalog, choose func(base.Candidate)) *pickerDialog[base.Candidate] {
	return newPickerDialog(pickerDialogConfig[base.Candidate]{
		stack: a.stack, title: title,
		verb: func(item base.Candidate) string {
			if catalog.arguments(item.Text).Required() {
				return "add arguments"
			}
			return "run"
		},
		pickerConfig: pickerConfig[base.Candidate]{
			placeholder: "search commands", column: commandDetailColumn, choose: choose,
			source: func(_ context.Context, query string, deliver func(base.Matches[base.Candidate])) {
				deliver(base.Matches[base.Candidate]{Items: catalog.choices(query, a)})
			},
			label:   base.Candidate.DisplayLabel,
			detail:  func(item base.Candidate) string { return item.Detail },
			aside:   func(item base.Candidate) text.Line { return text.Line{{Text: catalog.shortcut(item.Text)}} },
			matched: func(item base.Candidate) ([]int, []int) { return item.LabelMatches, item.DetailMatches },
			heading: func(item base.Candidate) (string, bool) { return item.Label, item.Text == "" },
		},
	})
}

// choices are the commands for a palette. Found ones name their category
// themselves.
func (c *commandCatalog) choices(query string, host *app) []base.Candidate {
	query = strings.TrimPrefix(strings.TrimSpace(query), commandPrefix)
	if query == "" {
		return c.grouped(host)
	}
	found := c.search(query, host, func(command base.Command, availability extensions.CommandAvailability) string {
		return commandDetail(command, availability) + format.Separator + c.category(command.Name)
	})
	items := found.worded
	if len(items) == 0 {
		items = found.spelled
	}
	for i := range items {
		items[i] = items[i].WithPrefix(commandPrefix)
	}
	return items
}
